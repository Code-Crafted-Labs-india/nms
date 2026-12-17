package db

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DB provides the application's PostgreSQL connection pool.
type DB struct {
	Pool   *pgxpool.Pool
	logger *slog.Logger
}

// InitPool opens a connection pool and verifies database connectivity.
func InitPool(connString string, logger *slog.Logger) (*DB, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Parse configuration details
	config, err := pgxpool.ParseConfig(connString)
	if err != nil {
		return nil, fmt.Errorf("unable to parse connection string: %w", err)
	}

	// Bound pool size and connection lifetime for this service instance.
	config.MaxConns = 25                      // Prevent overloading DB container
	config.MinConns = 5                       // Keep cold standbys open
	config.MaxConnLifetime = 30 * time.Minute // Cycle old connections
	config.MaxConnIdleTime = 5 * time.Minute  // Clean up unused resources

	// Instantiate connection pool
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("failed to create pool: %w", err)
	}

	// Verify the database engine is responsive
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database unreachable on ping: %w", err)
	}

	logger.Info("Successfully connected to TimescaleDB connection pool")
	return &DB{Pool: pool, logger: logger}, nil
}

// ============================================================================
// STARTUP SCHEMA SYNCHRONIZATION
// ============================================================================

// columnSpec describes the desired state of a single column.
type columnSpec struct {
	name      string
	dataType  string // SQL type for ADD COLUMN, e.g. "TEXT", "TIMESTAMPTZ"
	allowNull bool   // if true and column has NOT NULL, the constraint is dropped
	dropCol   bool   // if true, this column is a known relic and should be dropped
}

// tableSpec describes the desired state of a single table and its critical columns.
type tableSpec struct {
	name      string
	createDDL string       // Full CREATE TABLE IF NOT EXISTS statement
	columns   []columnSpec // Columns to inspect/patch after creation
}

// schema lists selected tables and columns that RunMigrations checks or repairs
// at startup. The complete fresh-database schema is defined in migration.sql.
var schema = []tableSpec{
	{
		name: "network_topology",
		// createDDL includes 'time' to match the live schema produced by the initial
		// migration pass (TimescaleDB partitions on this column).
		createDDL: `CREATE TABLE IF NOT EXISTS network_topology (
			id            SERIAL PRIMARY KEY,
			time          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			source_device TEXT,
			source_port   TEXT,
			target_device TEXT,
			target_port   TEXT,
			updated_at    TIMESTAMPTZ
		)`,
		columns: []columnSpec{
			{name: "source_device", dataType: "TEXT", allowNull: true},
			{name: "source_port", dataType: "TEXT", allowNull: true},
			{name: "target_device", dataType: "TEXT", allowNull: true},
			{name: "target_port", dataType: "TEXT", allowNull: true},
			{name: "updated_at", dataType: "TIMESTAMPTZ", allowNull: true},
		},
	},
	{
		// Telegraf writes raw IF-MIB columns to this table. These declarations keep
		// the interface reference nullable and ensure fields used by device detail
		// exist. Telegraf-specific columns not listed here remain writer-managed.
		name: "interface_performance_metrics",
		columns: []columnSpec{
			{name: "interface_id", dataType: "INT", allowNull: true},
			{name: "ifHighSpeed", dataType: "BIGINT", allowNull: true},
			{name: "ifHCInOctets", dataType: "NUMERIC", allowNull: true},
			{name: "ifHCOutOctets", dataType: "NUMERIC", allowNull: true},
		},
	},
	{
		// Keep device_id nullable for telemetry rows that do not map to inventory.
		name: "device_health_metrics",
		columns: []columnSpec{
			{name: "device_id", dataType: "INT", allowNull: true},
		},
	},
	{
		// Ensure the LLDP columns queried by topology sync have expected types.
		name: "snmp_lldp_topology",
		columns: []columnSpec{
			{name: "index", dataType: "TEXT", allowNull: true},
			{name: "lldp_rem_sys_name", dataType: "TEXT", allowNull: true},
			{name: "lldp_rem_chassis_id", dataType: "TEXT", allowNull: true},
			{name: "lldp_rem_port_id", dataType: "TEXT", allowNull: true},
			{name: "lldp_local_port_num", dataType: "INTEGER", allowNull: true},
			{name: "agent_host", dataType: "TEXT", allowNull: true},
		},
	},
	{
		// Remove obsolete columns found in older local database schemas.
		name: "devices",
		columns: []columnSpec{
			{name: "is_monitered", dataType: "BOOLEAN", allowNull: true, dropCol: true},
			{name: "device_id", dataType: "INT", allowNull: true, dropCol: true},
			{name: "asset_tag", dataType: "TEXT", allowNull: true},
			{name: "serial_number", dataType: "TEXT", allowNull: true},
			{name: "cpu_model", dataType: "TEXT", allowNull: true},
			{name: "firmware_version", dataType: "TEXT", allowNull: true},
			{name: "memory_total_kb", dataType: "BIGINT", allowNull: true},
		},
	},
	{
		// Device model catalog used by the device management API.
		name: "device_models",
		createDDL: `CREATE TABLE IF NOT EXISTS device_models (
			id         SERIAL PRIMARY KEY,
			series     TEXT NOT NULL,
			model_name TEXT NOT NULL,
			UNIQUE (model_name)
		)`,
		columns: []columnSpec{
			{name: "series", dataType: "TEXT", allowNull: false},
			{name: "model_name", dataType: "TEXT", allowNull: false},
		},
	},
	{
		name: "nms_runtime_settings",
		createDDL: `CREATE TABLE IF NOT EXISTS nms_runtime_settings (
			setting_key TEXT PRIMARY KEY,
			setting_value TEXT NOT NULL,
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		columns: []columnSpec{
			{name: "setting_value", dataType: "TEXT", allowNull: false},
			{name: "updated_at", dataType: "TIMESTAMPTZ", allowNull: false},
		},
	},
	{
		// Alarm lifecycle fields used by acknowledgement, suppression, and resolution.
		// alarm_id catalog:
		//   1=device_down  2=link_down  3=high_cpu  4=admin_oper_mismatch
		//   5=high_memory  6=snmp_failure
		name: "network_events",
		columns: []columnSpec{
			{name: "resolved_at", dataType: "TIMESTAMPTZ", allowNull: true},
			{name: "resolution_note", dataType: "TEXT", allowNull: true},
			{name: "acknowledged", dataType: "BOOLEAN", allowNull: false},
			{name: "acknowledged_at", dataType: "TIMESTAMPTZ", allowNull: true},
			{name: "acknowledged_by", dataType: "TEXT", allowNull: true},
			{name: "suppressed_until", dataType: "TIMESTAMPTZ", allowNull: true},
			{name: "suppression_reason", dataType: "TEXT", allowNull: true},
			{name: "assigned_to", dataType: "TEXT", allowNull: true},
			{name: "assigned_at", dataType: "TIMESTAMPTZ", allowNull: true},
			{name: "assigned_by", dataType: "TEXT", allowNull: true},
			{name: "source", dataType: "TEXT", allowNull: false},
			{name: "source_payload", dataType: "TEXT", allowNull: true},
		},
	},
	{
		name: "audit_events",
		createDDL: `CREATE TABLE IF NOT EXISTS audit_events (
			id BIGSERIAL PRIMARY KEY,
			occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			actor TEXT NOT NULL,
			action TEXT NOT NULL,
			outcome TEXT NOT NULL CHECK (outcome IN ('success', 'failure')),
			method TEXT NOT NULL DEFAULT '',
			path TEXT NOT NULL DEFAULT '',
			status_code INTEGER NOT NULL DEFAULT 0
		)`,
		columns: []columnSpec{
			{name: "occurred_at", dataType: "TIMESTAMPTZ", allowNull: false},
			{name: "actor", dataType: "TEXT", allowNull: false},
			{name: "action", dataType: "TEXT", allowNull: false},
			{name: "outcome", dataType: "TEXT", allowNull: false},
			{name: "method", dataType: "TEXT", allowNull: false},
			{name: "path", dataType: "TEXT", allowNull: false},
			{name: "status_code", dataType: "INTEGER", allowNull: false},
		},
	},
	{
		name: "configuration_changes",
		createDDL: `CREATE TABLE IF NOT EXISTS configuration_changes (
			id BIGSERIAL PRIMARY KEY,
			device_id INTEGER NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
			profile TEXT NOT NULL,
			operation TEXT NOT NULL,
			parameters JSONB NOT NULL,
			commands TEXT[] NOT NULL,
			status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'running', 'verified', 'rolled_back', 'rollback_failed', 'failed')),
			created_by TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			execution_started_at TIMESTAMPTZ,
			execution_completed_at TIMESTAMPTZ,
			execution_error TEXT NOT NULL DEFAULT ''
		)`,
		columns: []columnSpec{
			{name: "device_id", dataType: "INTEGER", allowNull: false},
			{name: "profile", dataType: "TEXT", allowNull: false},
			{name: "operation", dataType: "TEXT", allowNull: false},
			{name: "parameters", dataType: "JSONB", allowNull: false},
			{name: "commands", dataType: "TEXT[]", allowNull: false},
			{name: "status", dataType: "TEXT", allowNull: false},
			{name: "created_by", dataType: "TEXT", allowNull: false},
			{name: "created_at", dataType: "TIMESTAMPTZ", allowNull: false},
			{name: "execution_started_at", dataType: "TIMESTAMPTZ", allowNull: true},
			{name: "execution_completed_at", dataType: "TIMESTAMPTZ", allowNull: true},
			{name: "execution_error", dataType: "TEXT", allowNull: false},
		},
	},
	{
		name: "configuration_templates",
		createDDL: `CREATE TABLE IF NOT EXISTS configuration_templates (
			id BIGSERIAL PRIMARY KEY,
			name TEXT NOT NULL,
			vendor TEXT NOT NULL,
			model TEXT NOT NULL,
			os_family TEXT NOT NULL,
			os_version TEXT NOT NULL,
			profile TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			commands TEXT[] NOT NULL,
			created_by TEXT NOT NULL,
			updated_by TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			UNIQUE (name, model, os_version)
		)`,
		columns: []columnSpec{
			{name: "name", dataType: "TEXT", allowNull: false},
			{name: "vendor", dataType: "TEXT", allowNull: false},
			{name: "model", dataType: "TEXT", allowNull: false},
			{name: "os_family", dataType: "TEXT", allowNull: false},
			{name: "os_version", dataType: "TEXT", allowNull: false},
			{name: "profile", dataType: "TEXT", allowNull: false},
			{name: "description", dataType: "TEXT", allowNull: false},
			{name: "commands", dataType: "TEXT[]", allowNull: false},
			{name: "created_by", dataType: "TEXT", allowNull: false},
			{name: "updated_by", dataType: "TEXT", allowNull: false},
			{name: "created_at", dataType: "TIMESTAMPTZ", allowNull: false},
			{name: "updated_at", dataType: "TIMESTAMPTZ", allowNull: false},
		},
	},
}

// RunMigrations applies the selected idempotent schema repairs and catalog seed
// used by this application. It runs before background workers start.
func RunMigrations(ctx context.Context, database *DB, logger *slog.Logger) error {
	logger.Info("[Schema Sync] Starting schema synchronization pass...")

	for _, table := range schema {
		if err := syncTable(ctx, database, logger, table); err != nil {
			return fmt.Errorf("schema sync failed on table '%s': %w", table.name, err)
		}
	}
	if _, err := database.Pool.Exec(ctx, `ALTER TABLE network_events ADD COLUMN IF NOT EXISTS id BIGSERIAL`); err != nil {
		return fmt.Errorf("network event identity migration failed: %w", err)
	}
	if _, err := database.Pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS alarm_maintenance_windows (
			id BIGSERIAL PRIMARY KEY,
			name TEXT NOT NULL,
			device_id INT REFERENCES devices(id) ON DELETE CASCADE,
			starts_at TIMESTAMPTZ NOT NULL,
			ends_at TIMESTAMPTZ NOT NULL,
			reason TEXT,
			created_by TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			CHECK (ends_at > starts_at)
		)
	`); err != nil {
		return fmt.Errorf("alarm maintenance schema synchronization failed: %w", err)
	}
	if _, err := database.Pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS notification_policies (
			id BIGSERIAL PRIMARY KEY,
			name TEXT NOT NULL,
			enabled BOOLEAN NOT NULL DEFAULT TRUE,
			severity_filter TEXT NOT NULL DEFAULT 'ALL',
			target_type TEXT NOT NULL,
			target TEXT NOT NULL,
			created_by TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		CREATE TABLE IF NOT EXISTS notification_deliveries (
			id BIGSERIAL PRIMARY KEY,
			policy_id BIGINT REFERENCES notification_policies(id) ON DELETE CASCADE,
			alarm_id BIGINT,
			status TEXT NOT NULL,
			attempts INTEGER NOT NULL DEFAULT 0,
			last_attempt_at TIMESTAMPTZ,
			error TEXT,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
	`); err != nil {
		return fmt.Errorf("notification schema synchronization failed: %w", err)
	}
	if _, err := database.Pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS discovery_rules (
			id BIGSERIAL PRIMARY KEY, name TEXT NOT NULL, cidr TEXT NOT NULL,
			snmp_community TEXT NOT NULL DEFAULT 'public', snmp_version TEXT NOT NULL DEFAULT 'v2c',
			enabled BOOLEAN NOT NULL DEFAULT TRUE, created_by TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		CREATE TABLE IF NOT EXISTS dynamic_groups (
			id BIGSERIAL PRIMARY KEY, name TEXT NOT NULL, match_field TEXT NOT NULL,
			match_value TEXT NOT NULL, created_by TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		CREATE TABLE IF NOT EXISTS dashboard_layouts (
			id BIGSERIAL PRIMARY KEY, owner_name TEXT NOT NULL, name TEXT NOT NULL,
			layout_json JSONB NOT NULL DEFAULT '[]'::jsonb, updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			UNIQUE(owner_name,name)
		);
		CREATE TABLE IF NOT EXISTS configuration_archives (
			id BIGSERIAL PRIMARY KEY, device_id INT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
			captured_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), source TEXT NOT NULL, size_bytes BIGINT NOT NULL DEFAULT 0,
			checksum TEXT, firmware_version TEXT, content_encrypted BOOLEAN NOT NULL DEFAULT FALSE,
			content TEXT, created_by TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS flow_samples (
			time TIMESTAMPTZ NOT NULL, device_id INT REFERENCES devices(id) ON DELETE CASCADE,
			source_address INET, destination_address INET, source_port INT, destination_port INT,
			protocol TEXT, bytes BIGINT NOT NULL DEFAULT 0, packets BIGINT NOT NULL DEFAULT 0
		);
		CREATE TABLE IF NOT EXISTS firmware_images (
			id BIGSERIAL PRIMARY KEY, vendor TEXT NOT NULL, model TEXT NOT NULL,
			firmware_version TEXT NOT NULL, image_uri TEXT, checksum TEXT,
			approved BOOLEAN NOT NULL DEFAULT FALSE, created_by TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
	`); err != nil {
		return fmt.Errorf("product feature schema synchronization failed: %w", err)
	}
	authSchema := []string{
		`CREATE TABLE IF NOT EXISTS auth_roles (
			id BIGSERIAL PRIMARY KEY,
			slug TEXT NOT NULL UNIQUE,
			description TEXT NOT NULL DEFAULT '',
			is_system BOOLEAN NOT NULL DEFAULT FALSE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			CHECK (slug ~ '^[a-z][a-z0-9_-]{1,31}$')
		)`,
		`CREATE TABLE IF NOT EXISTS auth_permissions (
			code TEXT PRIMARY KEY,
			description TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS auth_role_permissions (
			role_id BIGINT NOT NULL REFERENCES auth_roles(id) ON DELETE CASCADE,
			permission_code TEXT NOT NULL REFERENCES auth_permissions(code) ON DELETE CASCADE,
			PRIMARY KEY (role_id, permission_code)
		)`,
		`CREATE TABLE IF NOT EXISTS auth_users (
			id BIGSERIAL PRIMARY KEY,
			username TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			role_id BIGINT NOT NULL REFERENCES auth_roles(id),
			is_active BOOLEAN NOT NULL DEFAULT TRUE,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			CHECK (username ~ '^[a-zA-Z0-9_.-]{3,64}$')
		)`,
		`CREATE TABLE IF NOT EXISTS auth_sessions (
			user_id BIGINT PRIMARY KEY REFERENCES auth_users(id) ON DELETE CASCADE,
			session_hash TEXT NOT NULL UNIQUE,
			expires_at TIMESTAMPTZ NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS idx_auth_sessions_expires_at ON auth_sessions (expires_at)`,
	}
	for _, statement := range authSchema {
		if _, err := database.Pool.Exec(ctx, statement); err != nil {
			return fmt.Errorf("authentication schema synchronization failed: %w", err)
		}
	}
	if _, err := database.Pool.Exec(ctx, `ALTER TABLE configuration_changes DROP CONSTRAINT IF EXISTS configuration_changes_status_check`); err != nil {
		return fmt.Errorf("configuration execution status constraint removal failed: %w", err)
	}
	if _, err := database.Pool.Exec(ctx, `
		ALTER TABLE configuration_changes
			ADD CONSTRAINT configuration_changes_status_check
			CHECK (status IN ('draft', 'running', 'sent', 'verified', 'rolled_back', 'rollback_failed', 'failed'))
	`); err != nil {
		return fmt.Errorf("configuration execution status migration failed: %w", err)
	}
	if _, err := database.Pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS snmp_device_health (
			time TIMESTAMPTZ NOT NULL,
			agent_host TEXT,
			host TEXT,
			"sysName" TEXT,
			"sysUpTime" BIGINT,
			"sysDescr" TEXT,
			"sysObjectID" TEXT,
			cpu_idle DOUBLE PRECISION,
			cpu_load_1 DOUBLE PRECISION,
			mem_total_kb BIGINT,
			mem_available_kb BIGINT,
			mem_used_bytes BIGINT,
			mem_free_bytes BIGINT
		);
	`); err != nil {
		return fmt.Errorf("SNMP identity schema synchronization failed: %w", err)
	}
	if _, err := database.Pool.Exec(ctx, `
		ALTER TABLE snmp_device_health
			ADD COLUMN IF NOT EXISTS "sysUpTime" BIGINT,
			ADD COLUMN IF NOT EXISTS "sysDescr" TEXT,
			ADD COLUMN IF NOT EXISTS "sysObjectID" TEXT,
			ADD COLUMN IF NOT EXISTS cpu_idle DOUBLE PRECISION,
			ADD COLUMN IF NOT EXISTS cpu_load_1 DOUBLE PRECISION,
			ADD COLUMN IF NOT EXISTS mem_total_kb BIGINT,
			ADD COLUMN IF NOT EXISTS mem_available_kb BIGINT,
			ADD COLUMN IF NOT EXISTS mem_used_bytes BIGINT,
			ADD COLUMN IF NOT EXISTS mem_free_bytes BIGINT
	`); err != nil {
		return fmt.Errorf("SNMP identity columns synchronization failed: %w", err)
	}

	// Seed the device_models catalog after the table is confirmed to exist.
	if err := seedDeviceModels(ctx, database, logger); err != nil {
		return fmt.Errorf("device_models seeding failed: %w", err)
	}
	if err := seedMockTopology(ctx, database, logger); err != nil {
		return fmt.Errorf("mock topology seeding failed: %w", err)
	}
	if _, err := database.Pool.Exec(ctx, `
		INSERT INTO nms_runtime_settings (setting_key, setting_value)
		VALUES ('monitoring_mode', 'test')
		ON CONFLICT (setting_key) DO NOTHING
	`); err != nil {
		return fmt.Errorf("monitoring mode initialization failed: %w", err)
	}

	if err := verifyDeviceModelCount(ctx, database, logger); err != nil {
		logger.Warn("[Schema Sync] Device model catalog count discrepancy detected", "err", err)
	}
	if _, err := database.Pool.Exec(ctx, `CREATE INDEX IF NOT EXISTS idx_audit_events_occurred_at ON audit_events (occurred_at DESC)`); err != nil {
		return fmt.Errorf("audit event index creation failed: %w", err)
	}
	if _, err := database.Pool.Exec(ctx, `CREATE INDEX IF NOT EXISTS idx_configuration_changes_created_at ON configuration_changes (created_at DESC)`); err != nil {
		return fmt.Errorf("configuration plan index creation failed: %w", err)
	}
	if _, err := database.Pool.Exec(ctx, `CREATE INDEX IF NOT EXISTS idx_configuration_templates_updated_at ON configuration_templates (updated_at DESC)`); err != nil {
		return fmt.Errorf("configuration template index creation failed: %w", err)
	}

	logger.Info("[Schema Sync] Selected schema checks completed.")
	return nil
}

// seedMockTopology makes the demo topology available on every application
// startup, including builds that reuse an existing database volume. Every edge
// is restricted to inventory rows whose hostnames use the mock- prefix.
func seedMockTopology(ctx context.Context, database *DB, logger *slog.Logger) error {
	tag, err := database.Pool.Exec(ctx, `
		INSERT INTO network_topology (
			source_device, source_port, target_device, target_port, updated_at
		)
		SELECT edge.source_device, edge.source_port, edge.target_device, edge.target_port, NOW()
		FROM (VALUES
			('mock-core-01',   'TenGigabitEthernet0/49', 'mock-router-01', 'TenGigabitEthernet0/49'),
			('mock-core-01',   'TenGigabitEthernet0/50', 'mock-router-02', 'TenGigabitEthernet0/49'),
			('mock-router-01', 'GigabitEthernet0/1',     'mock-switch-01', 'GigabitEthernet0/1'),
			('mock-router-02', 'GigabitEthernet0/1',     'mock-switch-02', 'GigabitEthernet0/1'),
			('mock-switch-01', 'GigabitEthernet0/2',    'mock-switch-02', 'GigabitEthernet0/2')
		) AS edge(source_device, source_port, target_device, target_port)
		JOIN devices source ON source.hostname = edge.source_device
		JOIN devices target ON target.hostname = edge.target_device
		WHERE LOWER(source.hostname) LIKE 'mock-%'
		  AND LOWER(target.hostname) LIKE 'mock-%'
		  AND NOT EXISTS (
			  SELECT 1 FROM network_topology existing
			  WHERE existing.source_device = edge.source_device
			    AND existing.source_port IS NOT DISTINCT FROM edge.source_port
			    AND existing.target_device = edge.target_device
			    AND existing.target_port IS NOT DISTINCT FROM edge.target_port
		  )
	`)
	if err != nil {
		return err
	}
	logger.Info("[Schema Sync] Mock topology seed checked", "edges_added", tag.RowsAffected())
	return nil
}

// RecordAuditEvent appends a metadata-only authentication or API activity event.
// Request bodies, credentials, query strings, and client addresses are excluded.
func (database *DB) RecordAuditEvent(ctx context.Context, actor, action, outcome, method, path string, statusCode int) error {
	_, err := database.Pool.Exec(ctx, `
		INSERT INTO audit_events (actor, action, outcome, method, path, status_code)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, actor, action, outcome, method, path, statusCode)
	return err
}

// syncTable ensures a single table and its required columns conform to spec.
func syncTable(ctx context.Context, database *DB, logger *slog.Logger, spec tableSpec) error {
	exists, err := tableExists(ctx, database, spec.name)
	if err != nil {
		return err
	}

	if !exists {
		if spec.createDDL == "" {
			// Table is Telegraf-managed — we can only patch it once it appears.
			logger.Warn("[Schema Sync] Table not yet created — skipping (will be created by Telegraf)", "table", spec.name)
			return nil
		}
		logger.Info("[Schema Sync] Table missing — creating now", "table", spec.name)
		if _, err := database.Pool.Exec(ctx, spec.createDDL); err != nil {
			return fmt.Errorf("CREATE TABLE failed: %w", err)
		}
		logger.Info("[Schema Sync] Table created successfully", "table", spec.name)
	} else {
		logger.Info("[Schema Sync] Table already exists — skipping creation", "table", spec.name)
	}

	// Patch columns regardless of whether the table was just created or pre-existed.
	for _, col := range spec.columns {
		if err := syncColumn(ctx, database, logger, spec.name, col); err != nil {
			return err
		}
	}

	return nil
}

// syncColumn inspects a single column and applies ADD COLUMN, DROP COLUMN, or DROP NOT NULL as needed.
func syncColumn(ctx context.Context, database *DB, logger *slog.Logger, tableName string, col columnSpec) error {
	columnName := `"` + strings.ReplaceAll(col.name, `"`, `""`) + `"`
	isNullable, colExists, err := columnInfo(ctx, database, tableName, col.name)
	if err != nil {
		return err
	}

	// Drop obsolete columns identified in earlier local schemas.
	if col.dropCol {
		if !colExists {
			logger.Info("[Schema Sync] Relic column already absent — no action taken", "table", tableName, "column", col.name)
			return nil
		}
		logger.Warn("[Schema Sync] Relic column detected — dropping", "table", tableName, "column", col.name)
		ddl := fmt.Sprintf("ALTER TABLE %s DROP COLUMN IF EXISTS %s", tableName, columnName)
		if _, err := database.Pool.Exec(ctx, ddl); err != nil {
			return fmt.Errorf("DROP COLUMN failed on %s.%s: %w", tableName, col.name, err)
		}
		logger.Info("[Schema Sync] Relic column dropped successfully", "table", tableName, "column", col.name)
		return nil
	}

	if !colExists {
		logger.Info("[Schema Sync] Column missing — adding now", "table", tableName, "column", col.name, "type", col.dataType)
		ddl := fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s %s", tableName, columnName, col.dataType)
		if _, err := database.Pool.Exec(ctx, ddl); err != nil {
			return fmt.Errorf("ADD COLUMN failed on %s.%s: %w", tableName, col.name, err)
		}
		logger.Info("[Schema Sync] Column added successfully", "table", tableName, "column", col.name)
		return nil
	}

	// Column exists — check if the NOT NULL constraint needs to be relaxed.
	if col.allowNull && !isNullable {
		logger.Warn("[Schema Sync] NOT NULL constraint detected on nullable column — dropping constraint",
			"table", tableName, "column", col.name)
		ddl := fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP NOT NULL", tableName, columnName)
		if _, err := database.Pool.Exec(ctx, ddl); err != nil {
			return fmt.Errorf("DROP NOT NULL failed on %s.%s: %w", tableName, col.name, err)
		}
		logger.Info("[Schema Sync] NOT NULL constraint dropped successfully", "table", tableName, "column", col.name)
		return nil
	}

	logger.Info("[Schema Sync] Column already in desired state — no action taken", "table", tableName, "column", col.name)
	return nil
}

// tableExists queries information_schema to check if a table exists in the public schema.
func tableExists(ctx context.Context, database *DB, tableName string) (bool, error) {
	var exists bool
	err := database.Pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = 'public'
			AND   table_name   = $1
		)
	`, tableName).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("tableExists query failed for '%s': %w", tableName, err)
	}
	return exists, nil
}

// columnInfo queries information_schema for a column's existence and nullability.
// Returns (isNullable bool, exists bool, err error).
func columnInfo(ctx context.Context, database *DB, tableName, columnName string) (bool, bool, error) {
	var isNullableStr string
	err := database.Pool.QueryRow(ctx, `
		SELECT is_nullable
		FROM information_schema.columns
		WHERE table_schema = 'public'
		AND   table_name   = $1
		AND   column_name  = $2
	`, tableName, columnName).Scan(&isNullableStr)

	if err == pgx.ErrNoRows {
		return false, false, nil // Column does not exist
	}
	if err != nil {
		return false, false, fmt.Errorf("columnInfo query failed for %s.%s: %w", tableName, columnName, err)
	}

	// information_schema.columns.is_nullable returns 'YES' or 'NO'
	return isNullableStr == "YES", true, nil
}

// ============================================================================
// DEVICE MODEL CATALOG — add new models here, engine detects and inserts missing
// ============================================================================

type deviceModel struct {
	Series    string
	ModelName string
	DataNote  string // Optional: populated for known data quality issues
}

// deviceModelCatalog is the authoritative Go-side list of supported hardware SKUs.
// To register a new model, append an entry here — RunMigrations will detect it is
// absent from the DB and insert it automatically on the next startup.
var deviceModelCatalog = []deviceModel{
	// ATS-3900-24P6X — Type 3 command reference and AOS 3.3.1.1 evidence.
	{Series: "ATS-3900", ModelName: "ATS-3900-24P6X"},

	// Cisco NCS 540 Series — sysObjectID: 1.3.6.1.4.1.9.1.3009
	{Series: "NCS-540", ModelName: "NCS 540"},

	// Cisco NCS 540-24Z8Q2C-SYS — sysObjectID: 1.3.6.1.4.1.9.1.2981
	{Series: "NCS-540", ModelName: "NCS 540-24Z8Q2C-SYS"},

	// Cisco NCS 540X-16Z4G8Q2C-A — sysObjectID: 1.3.6.1.4.1.9.1.2983
	{Series: "NCS-540", ModelName: "NCS 540X-16Z4G8Q2C-A"},

	// Unknown/auto-discovered placeholder — used by the auto-discovery engine
	// when a device is detected on the network but not yet classified.
	// This entry keeps the catalog gate from rejecting auto-discovered rows.
	{Series: "UNCLASSIFIED", ModelName: "unknown_discovered"},
}

// seedDeviceModels performs a modular, idempotent upsert of all entries in
// deviceModelCatalog. Only rows absent from the database are inserted —
// existing rows are untouched (ON CONFLICT DO NOTHING on the UNIQUE model_name).
func seedDeviceModels(ctx context.Context, database *DB, logger *slog.Logger) error {
	inserted := 0
	skipped := 0

	for _, m := range deviceModelCatalog {
		if m.DataNote != "" {
			logger.Warn("[Device Catalog] Data quality flag", "model", m.ModelName, "series", m.Series, "note", m.DataNote)
		}

		tag, err := database.Pool.Exec(ctx, `
			INSERT INTO device_models (series, model_name)
			VALUES ($1, $2)
			ON CONFLICT (model_name) DO NOTHING
		`, m.Series, m.ModelName)
		if err != nil {
			return fmt.Errorf("seedDeviceModels: insert failed for model '%s': %w", m.ModelName, err)
		}

		if tag.RowsAffected() > 0 {
			logger.Info("[Device Catalog] Model registered", "series", m.Series, "model", m.ModelName)
			inserted++
		} else {
			skipped++
		}
	}

	logger.Info("[Device Catalog] Seed pass complete", "inserted", inserted, "already_present", skipped)
	return nil
}

// verifyDeviceModelCount queries the live count of device_models and compares it
// against the expected count from the Go-side catalog. Discrepancies are logged
// as warnings so operators can investigate without causing a startup failure.
func verifyDeviceModelCount(ctx context.Context, database *DB, logger *slog.Logger) error {
	expected := len(deviceModelCatalog)

	var actual int
	err := database.Pool.QueryRow(ctx, "SELECT COUNT(*) FROM device_models").Scan(&actual)
	if err != nil {
		return fmt.Errorf("verifyDeviceModelCount: count query failed: %w", err)
	}

	if actual != expected {
		return fmt.Errorf("catalog count mismatch: Go catalog has %d entries, database has %d — investigate device_models table", expected, actual)
	}

	logger.Info("[Device Catalog] Count verification passed", "expected", expected, "actual", actual)
	return nil
}

// ============================================================================
// DATABASE QUERY HELPERS
// ============================================================================

// Close releases the pooled database connections.
func (db *DB) Close() {
	if db.Pool != nil {
		db.Pool.Close()
		db.logger.Info("TimescaleDB connection pool closed safely")
	}
}

func (db *DB) SelectIdAndIp(ctx context.Context) (pgx.Rows, error) {
	res, err := db.Pool.Query(ctx, `
		SELECT d.id, d.ip_address::text
		FROM devices d
		WHERE d.is_monitored = TRUE
		  AND d.device_type <> 'unknown_discovered'
		  AND ((SELECT setting_value FROM nms_runtime_settings WHERE setting_key = 'monitoring_mode') = 'test' AND LOWER(d.hostname) LIKE 'mock-%'
		    OR (SELECT setting_value FROM nms_runtime_settings WHERE setting_key = 'monitoring_mode') = 'production' AND LOWER(d.hostname) NOT LIKE 'mock-%')
	`)
	if err != nil {
		return nil, err
	}

	return res, nil
}
