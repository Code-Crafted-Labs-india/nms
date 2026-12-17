package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"nms-middleware/alert"
	"nms-middleware/credentialstore"
	"nms-middleware/db"
	"nms-middleware/discovery"
	"nms-middleware/handlers"
	"nms-middleware/opmanager"
	"nms-middleware/ping"
	"nms-middleware/switchssh"
	"nms-middleware/telegrafconfig"
	"nms-middleware/topology"
)

type config struct {
	dbDsn string
	env   string
}

type application struct {
	config         config
	logger         *slog.Logger
	db             *db.DB
	opManager      *opmanager.Client
	sshCredentials credentialstore.SSHCredentialProvider
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "bootstrap-admin" {
		if err := runBootstrapAdmin(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	var cfg config

	dsnDefault := os.Getenv("NMS_DB_DSN")
	if dsnDefault == "" {
		dsnDefault = "postgres://postgres@localhost:5432/nms_db?sslmode=disable"
	}
	flag.StringVar(&cfg.dbDsn, "db-dsn", dsnDefault, "PostgreSQL connection DSN")
	flag.StringVar(&cfg.env, "env", "development", "Environment (development|production)")
	flag.Parse()

	var logger *slog.Logger
	if cfg.env == "production" {
		logger = slog.New(slog.NewJSONHandler(os.Stdout, nil))
	} else {
		logger = slog.New(slog.NewTextHandler(os.Stdout, nil))
	}

	openBao, err := credentialstore.NewOpenBaoFromEnv()
	if err != nil && err != credentialstore.ErrNotConfigured {
		logger.Error("Device credential store configuration rejected", "error", err)
		os.Exit(1)
	}
	var sshCredentials credentialstore.SSHCredentialProvider
	if openBao == nil {
		logger.Info("Device credential store is not configured; configuration execution requests will fail closed")
	} else {
		sshCredentials = openBao
		logger.Info("OpenBao credential lookup is configured; only registered device strategies can be executed")
	}

	opManagerClient, err := opmanager.NewClient(
		os.Getenv("OPMANAGER_BASE_URL"),
		os.Getenv("OPMANAGER_API_KEY"),
		nil,
	)
	if err != nil {
		logger.Error("OpManager integration configuration rejected", "error", err)
		os.Exit(1)
	}

	// Boot up connection layer
	database, err := db.InitPool(cfg.dbDsn, logger)
	if err != nil {
		logger.Error("fatal system failure initializing storage pool", "error", err)
		os.Exit(1)
	}

	app := &application{
		config:         cfg,
		logger:         logger,
		db:             database,
		opManager:      opManagerClient,
		sshCredentials: sshCredentials,
	}
	// 1. Initialize the managed root context to automatically catch OS termination events
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Apply the selected startup schema repairs before starting worker loops.
	if err := db.RunMigrations(ctx, database, logger); err != nil {
		logger.Error("Failed to migrate database", "error", err)
		os.Exit(1)
	}
	if err := handlers.SeedRBAC(ctx, database); err != nil {
		logger.Error("Failed to seed RBAC catalog", "error", err)
		os.Exit(1)
	}

	sessions, err := handlers.NewSessionStore(database, os.Getenv("NMS_JWT_SECRET"))
	if err != nil {
		logger.Error("authentication configuration rejected", "error", err)
		os.Exit(1)
	}
	sessions.SetAuditRecorder(func(ctx context.Context, actor, action, outcome, method, path string, status int) error {
		writeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if err := database.RecordAuditEvent(writeCtx, actor, action, outcome, method, path, status); err != nil {
			logger.Error("failed to persist authentication audit event", "action", action, "outcome", outcome, "error", err)
			return err
		}
		return nil
	})

	// Render the initial Telegraf input config before the collector is marked
	// healthy; later inventory changes are reconciled by the background loop.
	telegrafConfigDir := os.Getenv("NMS_TELEGRAF_CONFIG_DIR")
	if telegrafConfigDir != "" {
		if _, err := telegrafconfig.Sync(ctx, database, telegrafConfigDir, logger); err != nil {
			logger.Error("failed to render initial Telegraf config", "error", err)
			os.Exit(1)
		}
		go telegrafconfig.Start(ctx, database, telegrafConfigDir, 15*time.Second, logger)
	}

	app.logger.Info("NMS Go Middleware application initialized successfully. Listening for pipeline updates...")

	// 2. Launch background engine loops
	pingSvc := ping.NewPingEngine(app.db, app.logger)
	go pingSvc.StartSweeper(ctx, 15*time.Second)

	// Fire up the structural network graph mapping package engine
	topology.StartTopologyEngine(ctx, app.db, 30*time.Second)

	// Fire up the auto-discovery engine
	discovery.StartDiscoveryEngine(ctx, database, 1*time.Minute)

	strategies := []alert.AlarmStrategy{
		alert.NewDeviceDownStrategy(logger, 1*time.Minute),
		alert.NewLinkStateStrategy(logger),
		alert.NewAdminOperMismatchStrategy(logger),
		alert.NewHighCPUUtilizationStrategy(logger, 85.0),                // Alarm #3 (CPU) — fires above 85%
		alert.NewHighMemoryUtilizationStrategy(logger, 80.0, 95.0),       // Alarm #3 (Memory) — warning=80%, critical=95%
		alert.NewSNMPCommunicationFailureStrategy(logger, 5*time.Minute), // Alarm #4 — stale window 5 min
	}
	logger.Info("Registered operational network alarm matrix successfully", "count", len(strategies))

	alertEngine := alert.NewEvaluateEngine(database, logger, strategies)
	alertEngine.StartWorkerPool(ctx, 5, 30*time.Second)
	alert.StartNotificationEngine(ctx, database, logger, 30*time.Second)
	alert.StartSyslogEngine(ctx, database, logger)

	// Initialize REST API multiplexer with request logger middleware
	mux := http.NewServeMux()
	audited := func(action, permission string, handler http.Handler) http.Handler {
		authorized := sessions.RequirePermission(permission, handlers.RequestLogger(handler))
		return sessions.Authenticate(handlers.AuditActivity(database, app.logger, action, authorized))
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.Handle("/api/session", handlers.RequestLogger(http.HandlerFunc(sessions.HandleSession)))
	mux.Handle("GET /api/v1/dashboard", audited("dashboard.read", "dashboard.read", handlers.DashboardHandler(database)))
	mux.Handle("GET /api/v1/monitoring-mode", audited("monitoring_mode.read", "monitoring_mode.read", handlers.MonitoringModeHandler(database)))
	mux.Handle("PUT /api/v1/monitoring-mode", audited("monitoring_mode.update", "monitoring_mode.manage", handlers.MonitoringModeHandler(database)))
	mux.Handle("GET /api/v1/device-models", audited("device_models.read", "device_models.read", handlers.DeviceModelsHandler(database)))
	mux.Handle("POST /api/devices", audited("devices.create", "devices.create", handlers.AddDeviceHandler(database)))
	mux.Handle("PUT /api/devices/{id}", audited("devices.update", "devices.update", handlers.EditDeviceHandler(database)))
	mux.Handle("DELETE /api/devices/{id}", audited("devices.delete", "devices.delete", handlers.DeleteDeviceHandler(database)))
	// Explicit OPTIONS routes for preflight on parameterized paths
	mux.Handle("OPTIONS /api/devices", handlers.RequestLogger(handlers.PreflightHandler()))
	mux.Handle("OPTIONS /api/devices/{id}", handlers.RequestLogger(handlers.PreflightHandler()))
	// P0 Inventory endpoints: paginated fleet list and per-device detail
	mux.Handle("GET /api/v1/devices", audited("devices.list", "inventory.read", handlers.InventoryHandler(database)))
	mux.Handle("GET /api/v1/devices/{id}", audited("devices.read", "inventory.read", handlers.DeviceDetailHandler(database)))
	mux.Handle("GET /api/v1/devices/{id}/interface-history", audited("devices.interface_history", "inventory.read", handlers.InterfaceHistoryHandler(database)))
	// Alarm management: resolve, acknowledge, and suppress
	mux.Handle("POST /api/v1/alarms/{id}/resolve", audited("alarms.resolve", "alarms.resolve", handlers.ResolveAlarmHandler(database)))
	mux.Handle("POST /api/v1/alarms/{id}/acknowledge", audited("alarms.acknowledge", "alarms.acknowledge", handlers.AcknowledgeAlarmHandler(database)))
	mux.Handle("POST /api/v1/alarms/{id}/suppress", audited("alarms.suppress", "alarms.suppress", handlers.SuppressAlarmHandler(database)))
	mux.Handle("POST /api/v1/alarms/{id}/assign", audited("alarms.assign", "alarms.assign", handlers.AssignAlarmHandler(database)))
	mux.Handle("GET /api/v1/maintenance-windows", audited("maintenance_windows.list", "alarms.maintenance.manage", handlers.MaintenanceWindowsHandler(database)))
	mux.Handle("POST /api/v1/maintenance-windows", audited("maintenance_windows.create", "alarms.maintenance.manage", handlers.MaintenanceWindowsHandler(database)))
	mux.Handle("GET /api/v1/notifications", audited("notifications.list", "notifications.manage", handlers.NotificationsHandler(database)))
	mux.Handle("POST /api/v1/notifications", audited("notifications.create", "notifications.manage", handlers.NotificationsHandler(database)))
	mux.Handle("POST /api/v1/events/trap", audited("events.trap", "events.ingest", handlers.TrapEventHandler(database)))
	mux.Handle("GET /api/v1/discovery-groups", audited("discovery_groups.list", "discovery.manage", handlers.DiscoveryGroupsHandler(database)))
	mux.Handle("POST /api/v1/discovery-groups", audited("discovery_groups.create", "discovery.manage", handlers.DiscoveryGroupsHandler(database)))
	mux.Handle("GET /api/v1/reports/inventory.csv", audited("reports.inventory", "reports.manage", handlers.InventoryReportHandler(database)))
	mux.Handle("GET /api/v1/dashboard-layouts", audited("dashboard_layouts.read", "dashboard.manage", handlers.DashboardLayoutsHandler(database)))
	mux.Handle("PUT /api/v1/dashboard-layouts", audited("dashboard_layouts.update", "dashboard.manage", handlers.DashboardLayoutsHandler(database)))
	mux.Handle("GET /api/v1/configuration/archives", audited("configuration.archives.read", "configuration.read", handlers.ConfigurationArchivesHandler(database)))
	mux.Handle("POST /api/v1/configuration/archives", audited("configuration.archives.create", "configuration.templates.manage", handlers.ConfigurationArchivesHandler(database)))
	mux.Handle("GET /api/v1/firmware", audited("firmware.read", "firmware.manage", handlers.FirmwareImagesHandler(database)))
	mux.Handle("POST /api/v1/firmware", audited("firmware.create", "firmware.manage", handlers.FirmwareImagesHandler(database)))
	mux.Handle("GET /api/v1/flows", audited("flows.read", "flows.read", handlers.FlowHandler(database)))
	mux.Handle("POST /api/v1/flows", audited("flows.ingest", "flows.manage", handlers.FlowHandler(database)))
	mux.Handle("GET /api/v1/audit", audited("audit.read", "audit.read", handlers.AuditEventsHandler(database)))
	mux.Handle("GET /api/v1/configuration/devices", audited("configuration.devices.read", "configuration.read", handlers.ConfigurationDevicesHandler(database)))
	mux.Handle("OPTIONS /api/v1/configuration/devices", handlers.RequestLogger(handlers.PreflightHandler()))
	mux.Handle("GET /api/v1/configuration/plans", audited("configuration.plans.read", "configuration.read", handlers.ConfigurationPlansHandler(database)))
	mux.Handle("POST /api/v1/configuration/plans", audited("configuration.plans.create", "configuration.draft.create", handlers.ConfigurationPlansHandler(database)))
	mux.Handle("OPTIONS /api/v1/configuration/plans", handlers.RequestLogger(handlers.PreflightHandler()))
	mux.Handle("GET /api/v1/configuration/templates", audited("configuration.templates.read", "configuration.read", handlers.ConfigurationTemplatesHandler(database)))
	mux.Handle("POST /api/v1/configuration/templates", audited("configuration.templates.create", "configuration.templates.manage", handlers.ConfigurationTemplatesHandler(database)))
	mux.Handle("PUT /api/v1/configuration/templates/{id}", audited("configuration.templates.update", "configuration.templates.manage", handlers.ConfigurationTemplatesHandler(database)))
	mux.Handle("DELETE /api/v1/configuration/templates/{id}", audited("configuration.templates.delete", "configuration.templates.manage", handlers.ConfigurationTemplatesHandler(database)))
	mux.Handle("POST /api/v1/configuration/templates/{id}/plans", audited("configuration.template.plan.create", "configuration.plan.create", handlers.ConfigurationTemplatePlanHandler(database)))
	mux.Handle("POST /api/v1/configuration/plans/{id}/execute", audited("configuration.plan.execute", "configuration.execute", handlers.ConfigurationPlanExecutionHandler(database, app.sshCredentials, switchssh.Client{})))
	mux.Handle("OPTIONS /api/v1/configuration/templates", handlers.RequestLogger(handlers.PreflightHandler()))
	mux.Handle("OPTIONS /api/v1/configuration/templates/{id}", handlers.RequestLogger(handlers.PreflightHandler()))
	mux.Handle("OPTIONS /api/v1/configuration/templates/{id}/plans", handlers.RequestLogger(handlers.PreflightHandler()))
	mux.Handle("OPTIONS /api/v1/configuration/plans/{id}/execute", handlers.RequestLogger(handlers.PreflightHandler()))
	mux.Handle("GET /api/v1/permissions", audited("permissions.read", "roles.manage", handlers.PermissionsHandler()))
	mux.Handle("GET /api/v1/roles", audited("roles.read", "roles.manage", handlers.RolesHandler(database)))
	mux.Handle("POST /api/v1/roles", audited("roles.create", "roles.manage", handlers.RolesHandler(database)))
	mux.Handle("PUT /api/v1/roles/{id}", audited("roles.update", "roles.manage", handlers.RoleHandler(database)))
	mux.Handle("DELETE /api/v1/roles/{id}", audited("roles.delete", "roles.manage", handlers.RoleHandler(database)))
	mux.Handle("GET /api/v1/users", audited("users.read", "users.manage", handlers.UsersHandler(database)))
	mux.Handle("POST /api/v1/users", audited("users.create", "users.manage", handlers.UsersHandler(database)))
	mux.Handle("PUT /api/v1/users/{id}", audited("users.update", "users.manage", handlers.UserHandler(database)))

	// Listen on the container interface so the UI proxy and other attached
	// services can reach the API. Compose does not publish this port to the host.
	httpServer := &http.Server{
		Addr:              ":8080",
		Handler:           handlers.SecurityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	go func() {
		app.logger.Info("Starting REST API server on :8080")
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			app.logger.Error("REST API server failed", "error", err)
		}
	}()

	app.logger.Info("NMS middleware is running. Press Ctrl+C to terminate.")

	// 3. Block the main thread right here until an OS signal cancels the context
	<-ctx.Done()

	app.logger.Warn("Caught termination signal. Initializing graceful engine teardown...")

	// 4. Give in-flight HTTP requests and background workers up to 10s to finish
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		app.logger.Error("HTTP server forced to close during shutdown", "error", err)
	} else {
		app.logger.Info("HTTP server shut down cleanly.")
	}

	// 5. Execute safe closure of the active TimescaleDB connection pool
	app.db.Close()
	app.logger.Info("NMS Middleware stopped cleanly. Goodbye.")
}
