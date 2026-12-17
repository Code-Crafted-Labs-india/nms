package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"nms-middleware/db"
)

// ============================================================================
// INVENTORY HANDLER — GET /api/v1/devices
// Returns a server-paginated device list with status, type, text, and monitored
// filters. The status filter is applied after the database page is fetched.
// ============================================================================

type InventoryDevice struct {
	ID              int      `json:"id"`
	Hostname        string   `json:"hostname"`
	IPAddress       string   `json:"ipAddress"`
	DeviceType      string   `json:"deviceType"`
	Location        string   `json:"location"`
	AssetTag        string   `json:"assetTag"`
	SerialNumber    string   `json:"serialNumber"`
	CpuModel        string   `json:"cpuModel"`
	FirmwareVersion string   `json:"firmwareVersion"`
	MemoryTotalKB   *int64   `json:"memoryTotalKb"`
	IsMonitored     bool     `json:"isMonitored"`
	SnmpVersion     string   `json:"snmpVersion"`
	CreatedAt       string   `json:"createdAt"`
	Status          string   `json:"status"` // online | offline | unknown
	RTTMs           *float64 `json:"rttMs"`
	PacketLoss      *float64 `json:"packetLoss"`
	OpenAlarms      int      `json:"openAlarms"`
	LastPoll        *string  `json:"lastPoll"`
	UpInterfaces    int      `json:"upInterfaces"`
	DownInterfaces  int      `json:"downInterfaces"`
}

type InventoryResponse struct {
	Devices    []InventoryDevice `json:"devices"`
	Total      int               `json:"total"`
	Page       int               `json:"page"`
	PageSize   int               `json:"pageSize"`
	TotalPages int               `json:"totalPages"`
}

func InventoryHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		q := r.URL.Query()

		// --- Pagination ---
		page, _ := strconv.Atoi(q.Get("page"))
		if page < 1 {
			page = 1
		}
		pageSize, _ := strconv.Atoi(q.Get("page_size"))
		if pageSize < 1 || pageSize > 200 {
			pageSize = 50
		}
		offset := (page - 1) * pageSize

		// --- Filters ---
		statusFilter := q.Get("status") // "online" | "offline" | "" (all)
		typeFilter := q.Get("type")     // free-text device_type match
		searchText := q.Get("q")        // hostname / IP free-text search
		monitoredOnly := q.Get("monitored") != "false"

		// Build dynamic WHERE clause.
		args := []any{}
		where := "WHERE " + deviceModePredicate("d")

		if monitoredOnly {
			where += " AND d.is_monitored = TRUE"
		}
		if typeFilter != "" {
			args = append(args, "%"+typeFilter+"%")
			where += fmt.Sprintf(" AND d.device_type ILIKE $%d", len(args))
		}
		if searchText != "" {
			args = append(args, "%"+searchText+"%", "%"+searchText+"%")
			where += fmt.Sprintf(" AND (d.hostname ILIKE $%d OR d.ip_address::text ILIKE $%d)", len(args)-1, len(args))
		}

		// Count total matching rows for pagination metadata.
		var total int
		countQuery := "SELECT COUNT(*) FROM devices d " + where
		if err := database.Pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
			jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "inventory count query failed"})
			return
		}

		// Main query: join latest ICMP status and open alarm count.
		args = append(args, pageSize, offset)
		pLimit := len(args) - 1
		pOffset := len(args)

		dataQuery := fmt.Sprintf(`
			SELECT
				d.id,
				d.hostname,
				d.ip_address::text,
				d.device_type,
				COALESCE(d.location, 'Unassigned'),
				COALESCE(d.asset_tag, ''),
				COALESCE(d.serial_number, ''),
				COALESCE(d.cpu_model, ''),
				COALESCE(d.firmware_version, ''),
				d.memory_total_kb,
				d.is_monitored,
				d.snmp_version,
				to_char(d.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
				CASE
					WHEN m.icmp_status = 1 THEN 'online'
					WHEN m.icmp_status = 0 THEN 'offline'
					ELSE 'unknown'
				END AS status,
				m.icmp_rtt_ms,
				m.icmp_packet_loss,
				COALESCE(alm.open_count, 0),
				to_char(m.time AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
				COALESCE(ifs.up_count, 0),
				COALESCE(ifs.down_count, 0)
			FROM devices d
			LEFT JOIN LATERAL (
				SELECT icmp_status, icmp_rtt_ms, icmp_packet_loss, time
				FROM device_health_metrics
				WHERE device_id = d.id
				ORDER BY time DESC LIMIT 1
			) m ON TRUE
			LEFT JOIN LATERAL (
				SELECT COUNT(*) AS open_count
				FROM network_events
				WHERE device_id = d.id AND resolved = FALSE
				  AND (suppressed_until IS NULL OR suppressed_until <= NOW())
				  AND NOT EXISTS (
				    SELECT 1 FROM alarm_maintenance_windows w
				    WHERE w.device_id=d.id AND NOW() BETWEEN w.starts_at AND w.ends_at
				  )
			) alm ON TRUE
			LEFT JOIN LATERAL (
				SELECT
					COUNT(*) FILTER (WHERE if_oper_status = 1) AS up_count,
					COUNT(*) FILTER (WHERE if_oper_status = 2) AS down_count
				FROM (
					SELECT DISTINCT ON (interface_id) interface_id, if_oper_status
					FROM interface_performance_metrics ipm
					JOIN interfaces i ON i.id = ipm.interface_id
					WHERE i.device_id = d.id AND ipm.time >= NOW() - INTERVAL '5 minutes'
					ORDER BY interface_id, ipm.time DESC
				) latest_if
			) ifs ON TRUE
			%s
			ORDER BY d.hostname
			LIMIT $%d OFFSET $%d
		`, where, pLimit, pOffset)

		rows, err := database.Pool.Query(ctx, dataQuery, args...)
		if err != nil {
			jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "inventory query failed"})
			return
		}
		defer rows.Close()

		devices := []InventoryDevice{}
		for rows.Next() {
			var item InventoryDevice
			var openAlarms int
			if err := rows.Scan(
				&item.ID, &item.Hostname, &item.IPAddress, &item.DeviceType,
				&item.Location, &item.AssetTag, &item.SerialNumber, &item.CpuModel,
				&item.FirmwareVersion, &item.MemoryTotalKB,
				&item.IsMonitored, &item.SnmpVersion, &item.CreatedAt,
				&item.Status, &item.RTTMs, &item.PacketLoss, &openAlarms,
				&item.LastPoll, &item.UpInterfaces, &item.DownInterfaces,
			); err != nil {
				rows.Close()
				jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "row scan failed"})
				return
			}
			item.OpenAlarms = openAlarms

			// Apply post-query status filter (cannot easily do in SQL without subquery ordering issues).
			if statusFilter != "" && item.Status != statusFilter {
				continue
			}
			devices = append(devices, item)
		}

		totalPages := (total + pageSize - 1) / pageSize

		writeJSON(w, http.StatusOK, InventoryResponse{
			Devices:    devices,
			Total:      total,
			Page:       page,
			PageSize:   pageSize,
			TotalPages: totalPages,
		})
	}
}

// ============================================================================
// DEVICE DETAIL HANDLER — GET /api/v1/devices/{id}
// Returns device identity, latest health, recent alarm rows, and live interface
// rates derived from the two latest raw IF-MIB samples per interface.
// ============================================================================

type DeviceInterface struct {
	ID           int      `json:"id"`
	IfIndex      int      `json:"ifIndex"`
	IfDescr      string   `json:"ifDescr"`
	Speed        *int64   `json:"speedBps"`
	RxBps        *float64 `json:"rxBps"`
	TxBps        *float64 `json:"txBps"`
	RxUtilPct    *float64 `json:"rxUtilizationPct"`
	TxUtilPct    *float64 `json:"txUtilizationPct"`
	OperStatus   int      `json:"operStatus"`
	AdminStatus  int      `json:"adminStatus"`
	RxBytesDelta *int64   `json:"rxBytesDelta"`
	TxBytesDelta *int64   `json:"txBytesDelta"`
	RxErrors     *int64   `json:"rxErrors"`
	TxErrors     *int64   `json:"txErrors"`
	RxDiscards   *int64   `json:"rxDiscards"`
	TxDiscards   *int64   `json:"txDiscards"`
	OpticalRxDbm *float64 `json:"opticalRxDbm"`
	OpticalTxDbm *float64 `json:"opticalTxDbm"`
	LastSeen     *string  `json:"lastSeen"`
}

type DeviceAlarm struct {
	ID                int     `json:"id"`
	Time              string  `json:"time"`
	Severity          string  `json:"severity"`
	EventType         string  `json:"eventType"`
	Message           string  `json:"message"`
	Resolved          bool    `json:"resolved"`
	ResolvedAt        *string `json:"resolvedAt"`
	ResolutionNote    *string `json:"resolutionNote"`
	Acknowledged      bool    `json:"acknowledged"`
	AcknowledgedAt    *string `json:"acknowledgedAt"`
	AcknowledgedBy    *string `json:"acknowledgedBy"`
	SuppressedUntil   *string `json:"suppressedUntil"`
	SuppressionReason *string `json:"suppressionReason"`
	AssignedTo        *string `json:"assignedTo"`
}

type DeviceDetail struct {
	// Identity
	ID              int    `json:"id"`
	Hostname        string `json:"hostname"`
	IPAddress       string `json:"ipAddress"`
	DeviceType      string `json:"deviceType"`
	Location        string `json:"location"`
	AssetTag        string `json:"assetTag"`
	SerialNumber    string `json:"serialNumber"`
	CpuModel        string `json:"cpuModel"`
	FirmwareVersion string `json:"firmwareVersion"`
	MemoryTotalKB   *int64 `json:"memoryTotalKb"`
	IsMonitored     bool   `json:"isMonitored"`
	SnmpVersion     string `json:"snmpVersion"`
	CreatedAt       string `json:"createdAt"`

	// Reachability
	Status     string   `json:"status"`
	RTTMs      *float64 `json:"rttMs"`
	PacketLoss *float64 `json:"packetLoss"`
	LastPoll   *string  `json:"lastPoll"`

	// Resource summary (latest values)
	CPUUtilization    *float64 `json:"cpuUtilization"`
	MemoryUtilization *float64 `json:"memoryUtilization"`
	HealthObservedAt  *string  `json:"healthObservedAt"`

	// Current alarms (unresolved)
	OpenAlarmCount int           `json:"openAlarmCount"`
	Alarms         []DeviceAlarm `json:"alarms"`

	// Interfaces (latest state)
	Interfaces []DeviceInterface `json:"interfaces"`
}

func DeviceDetailHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		idStr := r.PathValue("id")
		if idStr == "" {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "device ID is required"})
			return
		}

		var detail DeviceDetail

		// --- Identity row ---
		err := database.Pool.QueryRow(ctx, fmt.Sprintf(`
			SELECT id, hostname, ip_address::text, device_type,
			       COALESCE(location, 'Unassigned'), is_monitored, snmp_version,
			       to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
			       COALESCE(asset_tag, ''), COALESCE(serial_number, ''),
			       COALESCE(cpu_model, ''),
			       COALESCE(firmware_version,
			         (SELECT \"sysDescr\" FROM snmp_device_health
			          WHERE NULLIF(agent_host, '')::inet = d.ip_address
			            AND \"sysDescr\" IS NOT NULL
			          ORDER BY time DESC LIMIT 1),
			         ''),
			       memory_total_kb
			FROM devices d WHERE id = $1 AND %s
		`, deviceModePredicate("d")), idStr).Scan(
			&detail.ID, &detail.Hostname, &detail.IPAddress, &detail.DeviceType,
			&detail.Location, &detail.IsMonitored, &detail.SnmpVersion, &detail.CreatedAt,
			&detail.AssetTag, &detail.SerialNumber, &detail.CpuModel,
			&detail.FirmwareVersion, &detail.MemoryTotalKB,
		)
		if err != nil {
			jsonResponse(w, http.StatusNotFound, map[string]string{"error": "device not found"})
			return
		}

		// --- Latest reachability ---
		var icmpStatus *int
		_ = database.Pool.QueryRow(ctx, `
			SELECT icmp_status, icmp_rtt_ms, icmp_packet_loss,
			       to_char(time AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
			FROM device_health_metrics
			WHERE device_id = $1
			ORDER BY time DESC LIMIT 1
		`, detail.ID).Scan(&icmpStatus, &detail.RTTMs, &detail.PacketLoss, &detail.LastPoll)

		if icmpStatus == nil {
			detail.Status = "unknown"
		} else if *icmpStatus == 1 {
			detail.Status = "online"
		} else {
			detail.Status = "offline"
		}

		// --- CPU / Memory (latest from snmp_device_health) ---
		_ = database.Pool.QueryRow(ctx, `
			SELECT
				COALESCE(cpu_load_1, 100.0 - cpu_idle),
				COALESCE(
					CASE WHEN mem_used_bytes IS NOT NULL AND mem_free_bytes IS NOT NULL
					     THEN 100.0 * mem_used_bytes / NULLIF(mem_used_bytes + mem_free_bytes, 0)
					     ELSE 100.0 * (mem_total_kb - mem_available_kb) / NULLIF(mem_total_kb, 0)
					END
				),
				to_char(h.time AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
			FROM snmp_device_health h
			JOIN devices d ON d.ip_address = NULLIF(h.agent_host, '')::inet
			WHERE d.id = $1
			ORDER BY h.time DESC LIMIT 1
		`, detail.ID).Scan(&detail.CPUUtilization, &detail.MemoryUtilization, &detail.HealthObservedAt)

		// --- Open alarm count ---
		_ = database.Pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM network_events
			WHERE device_id = $1 AND resolved = FALSE
			  AND (suppressed_until IS NULL OR suppressed_until <= NOW())
			  AND NOT EXISTS (
			    SELECT 1 FROM alarm_maintenance_windows w
			    WHERE w.device_id=$1 AND NOW() BETWEEN w.starts_at AND w.ends_at
			  )
		`, detail.ID).Scan(&detail.OpenAlarmCount)

		// --- Recent alarms (last 50, including resolved) ---
		alarmRows, err := database.Pool.Query(ctx, `
			SELECT id, time, severity, event_type, COALESCE(message, ''), resolved,
			       to_char(resolved_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
			       resolution_note, acknowledged,
			       to_char(acknowledged_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
			       acknowledged_by,
			       to_char(suppressed_until AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
			       suppression_reason, assigned_to
			FROM network_events
			WHERE device_id = $1
			ORDER BY time DESC LIMIT 50
		`, detail.ID)
		if err == nil {
			defer alarmRows.Close()
			for alarmRows.Next() {
				var a DeviceAlarm
				var t time.Time
				if err := alarmRows.Scan(
					&a.ID, &t, &a.Severity, &a.EventType, &a.Message, &a.Resolved,
					&a.ResolvedAt, &a.ResolutionNote, &a.Acknowledged,
					&a.AcknowledgedAt, &a.AcknowledgedBy, &a.SuppressedUntil, &a.SuppressionReason,
					&a.AssignedTo,
				); err == nil {
					a.Time = t.UTC().Format(time.RFC3339)
					detail.Alarms = append(detail.Alarms, a)
				}
			}
		}
		if detail.Alarms == nil {
			detail.Alarms = []DeviceAlarm{}
		}

		// --- Interfaces and live utilization from the latest two SNMP samples ---
		ifRows, err := database.Pool.Query(ctx, `
			WITH ranked AS (
				SELECT time, "ifIndex"::INTEGER AS if_index,
				       COALESCE(NULLIF("ifDescr", ''), 'if' || "ifIndex"::TEXT) AS if_descr,
				       COALESCE(NULLIF("ifHighSpeed", 0)::BIGINT * 1000000, NULLIF("ifSpeed", 0)::BIGINT) AS speed_bps,
				       COALESCE("ifOperStatus", 0)::INTEGER AS oper_status,
				       COALESCE("ifAdminStatus", 0)::INTEGER AS admin_status,
				       "ifHCInOctets" AS rx64, "ifHCOutOctets" AS tx64,
				       "ifInOctets"::NUMERIC AS rx32, "ifOutOctets"::NUMERIC AS tx32,
				       COALESCE("ifInErrors", 0)::BIGINT AS rx_errors,
				       COALESCE("ifOutErrors", 0)::BIGINT AS tx_errors,
				       COALESCE("ifInDiscards", 0)::BIGINT AS rx_discards,
				       COALESCE("ifOutDiscards", 0)::BIGINT AS tx_discards,
				       optical_rx_dbm, optical_tx_dbm,
				       ROW_NUMBER() OVER (PARTITION BY "ifIndex" ORDER BY time DESC) AS sample_rank
				FROM interface_performance_metrics
				WHERE agent_host = $1 AND "ifIndex" IS NOT NULL
				  AND time >= NOW() - INTERVAL '5 minutes'
			), paired AS (
				SELECT curr.*, prev.time AS previous_time,
				       prev.rx64 AS previous_rx64, prev.tx64 AS previous_tx64,
				       prev.rx32 AS previous_rx32, prev.tx32 AS previous_tx32
				FROM ranked curr
				LEFT JOIN ranked prev ON prev.if_index = curr.if_index AND prev.sample_rank = 2
				WHERE curr.sample_rank = 1
			), deltas AS (
				SELECT paired.*,
				       EXTRACT(EPOCH FROM (time - previous_time)) AS elapsed_seconds,
				       CASE
				         WHEN previous_time IS NULL OR time <= previous_time THEN NULL
				         WHEN rx64 IS NOT NULL AND previous_rx64 IS NOT NULL AND rx64 >= previous_rx64 THEN rx64 - previous_rx64
				         WHEN rx64 IS NULL AND previous_rx64 IS NULL AND rx32 >= previous_rx32 THEN rx32 - previous_rx32
				         WHEN rx64 IS NULL AND previous_rx64 IS NULL
				              AND previous_rx32 >= 3865470566 AND rx32 <= 429496729 THEN 4294967296 - previous_rx32 + rx32
				         ELSE NULL
				       END AS rx_byte_delta,
				       CASE
				         WHEN previous_time IS NULL OR time <= previous_time THEN NULL
				         WHEN tx64 IS NOT NULL AND previous_tx64 IS NOT NULL AND tx64 >= previous_tx64 THEN tx64 - previous_tx64
				         WHEN tx64 IS NULL AND previous_tx64 IS NULL AND tx32 >= previous_tx32 THEN tx32 - previous_tx32
				         WHEN tx64 IS NULL AND previous_tx64 IS NULL
				              AND previous_tx32 >= 3865470566 AND tx32 <= 429496729 THEN 4294967296 - previous_tx32 + tx32
				         ELSE NULL
				       END AS tx_byte_delta
				FROM paired
			)
			SELECT if_index, if_descr, speed_bps, oper_status, admin_status,
			       rx_byte_delta::BIGINT, tx_byte_delta::BIGINT,
			       CASE WHEN elapsed_seconds BETWEEN 1 AND 300 AND rx_byte_delta IS NOT NULL
			            THEN (rx_byte_delta * 8 / elapsed_seconds)::DOUBLE PRECISION END AS rx_bps,
			       CASE WHEN elapsed_seconds BETWEEN 1 AND 300 AND tx_byte_delta IS NOT NULL
			            THEN (tx_byte_delta * 8 / elapsed_seconds)::DOUBLE PRECISION END AS tx_bps,
			       CASE WHEN speed_bps > 0 AND elapsed_seconds BETWEEN 1 AND 300 AND rx_byte_delta IS NOT NULL
			            THEN (100 * rx_byte_delta * 8 / elapsed_seconds / speed_bps)::DOUBLE PRECISION END AS rx_utilization,
			       CASE WHEN speed_bps > 0 AND elapsed_seconds BETWEEN 1 AND 300 AND tx_byte_delta IS NOT NULL
			            THEN (100 * tx_byte_delta * 8 / elapsed_seconds / speed_bps)::DOUBLE PRECISION END AS tx_utilization,
			       rx_errors, tx_errors, rx_discards, tx_discards, optical_rx_dbm, optical_tx_dbm,
			       to_char(time AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
			FROM deltas ORDER BY if_index
		`, detail.IPAddress)
		if err == nil {
			defer ifRows.Close()
			for ifRows.Next() {
				var iface DeviceInterface
				if err := ifRows.Scan(
					&iface.IfIndex, &iface.IfDescr, &iface.Speed,
					&iface.OperStatus, &iface.AdminStatus,
					&iface.RxBytesDelta, &iface.TxBytesDelta,
					&iface.RxBps, &iface.TxBps, &iface.RxUtilPct, &iface.TxUtilPct,
					&iface.RxErrors, &iface.TxErrors,
					&iface.RxDiscards, &iface.TxDiscards,
					&iface.OpticalRxDbm, &iface.OpticalTxDbm,
					&iface.LastSeen,
				); err == nil {
					iface.ID = iface.IfIndex
					detail.Interfaces = append(detail.Interfaces, iface)
				}
			}
		}
		if detail.Interfaces == nil {
			detail.Interfaces = []DeviceInterface{}
		}

		writeJSON(w, http.StatusOK, detail)
	}
}

// ============================================================================
// INTERFACE HISTORY — GET /api/v1/devices/{id}/interface-history
// Returns derived utilization and error/discard deltas for a single IF-MIB index.
// ============================================================================

type InterfaceHistoryPoint struct {
	Time       string   `json:"time"`
	RxBps      *float64 `json:"rxBps"`
	TxBps      *float64 `json:"txBps"`
	RxUtilPct  *float64 `json:"rxUtilizationPct"`
	TxUtilPct  *float64 `json:"txUtilizationPct"`
	RxErrors   *int64   `json:"rxErrorsDelta"`
	TxErrors   *int64   `json:"txErrorsDelta"`
	RxDiscards *int64   `json:"rxDiscardsDelta"`
	TxDiscards *int64   `json:"txDiscardsDelta"`
}

type InterfaceHistoryResponse struct {
	IfIndex int                     `json:"ifIndex"`
	IfDescr string                  `json:"ifDescr"`
	Minutes int                     `json:"minutes"`
	Points  []InterfaceHistoryPoint `json:"points"`
}

func InterfaceHistoryHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := r.PathValue("id")
		ifIndex, err := strconv.Atoi(r.URL.Query().Get("if_index"))
		if idStr == "" || err != nil || ifIndex < 1 {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "valid device ID and if_index are required"})
			return
		}
		minutes, err := strconv.Atoi(r.URL.Query().Get("minutes"))
		if err != nil || minutes <= 0 {
			minutes = 60
		}
		if minutes > 1440 {
			minutes = 1440
		}

		var address, descr string
		err = database.Pool.QueryRow(r.Context(), `
			SELECT d.ip_address::text,
			       COALESCE(NULLIF(p."ifDescr", ''),
			         'Interface ' || $2::text)
			FROM devices d
			LEFT JOIN LATERAL (
				SELECT "ifDescr"
				FROM interface_performance_metrics
				WHERE agent_host = d.ip_address::text
				  AND "ifIndex" = $2
				ORDER BY time DESC LIMIT 1
			) p ON TRUE
			WHERE d.id = $1
			  AND `+deviceModePredicate("d")+`
		`, idStr, ifIndex).Scan(&address, &descr)
		if err != nil {
			jsonResponse(w, http.StatusNotFound, map[string]string{"error": "device or interface not found"})
			return
		}

		rows, err := database.Pool.Query(r.Context(), `
			WITH ordered AS (
				SELECT time,
				       COALESCE(NULLIF("ifHighSpeed", 0)::BIGINT * 1000000,
				        NULLIF("ifSpeed", 0)::BIGINT) AS speed_bps,
				       "ifHCInOctets" AS rx64, "ifHCOutOctets" AS tx64,
				       "ifInOctets"::NUMERIC AS rx32, "ifOutOctets"::NUMERIC AS tx32,
				       COALESCE("ifInErrors", 0)::NUMERIC AS rx_errors,
				       COALESCE("ifOutErrors", 0)::NUMERIC AS tx_errors,
				       COALESCE("ifInDiscards", 0)::NUMERIC AS rx_discards,
				       COALESCE("ifOutDiscards", 0)::NUMERIC AS tx_discards,
				       LAG(time) OVER (ORDER BY time) AS prev_time,
				       LAG("ifHCInOctets") OVER (ORDER BY time) AS prev_rx64,
				       LAG("ifHCOutOctets") OVER (ORDER BY time) AS prev_tx64,
				       LAG("ifInOctets") OVER (ORDER BY time) AS prev_rx32,
				       LAG("ifOutOctets") OVER (ORDER BY time) AS prev_tx32,
				       LAG("ifInErrors") OVER (ORDER BY time) AS prev_rx_errors,
				       LAG("ifOutErrors") OVER (ORDER BY time) AS prev_tx_errors,
				       LAG("ifInDiscards") OVER (ORDER BY time) AS prev_rx_discards,
				       LAG("ifOutDiscards") OVER (ORDER BY time) AS prev_tx_discards
				FROM interface_performance_metrics
				WHERE agent_host = $1 AND "ifIndex" = $2
				  AND time >= NOW() - ($3 * INTERVAL '1 minute')
			), deltas AS (
				SELECT *,
				       EXTRACT(EPOCH FROM (time - prev_time)) AS elapsed_seconds,
				       CASE
				         WHEN prev_time IS NULL OR time <= prev_time THEN NULL
				         WHEN rx64 IS NOT NULL AND prev_rx64 IS NOT NULL AND rx64 >= prev_rx64 THEN rx64 - prev_rx64
				         WHEN rx64 IS NULL AND prev_rx64 IS NULL AND rx32 IS NOT NULL AND prev_rx32 IS NOT NULL AND rx32 >= prev_rx32 THEN rx32 - prev_rx32
				         WHEN rx64 IS NULL AND prev_rx64 IS NULL AND rx32 IS NOT NULL AND prev_rx32 IS NOT NULL
				              AND prev_rx32 >= 3865470566 AND rx32 <= 429496729 THEN 4294967296 - prev_rx32 + rx32
				         ELSE NULL
				       END AS rx_delta,
				       CASE
				         WHEN prev_time IS NULL OR time <= prev_time THEN NULL
				         WHEN tx64 IS NOT NULL AND prev_tx64 IS NOT NULL AND tx64 >= prev_tx64 THEN tx64 - prev_tx64
				         WHEN tx64 IS NULL AND prev_tx64 IS NULL AND tx32 IS NOT NULL AND prev_tx32 IS NOT NULL AND tx32 >= prev_tx32 THEN tx32 - prev_tx32
				         WHEN tx64 IS NULL AND prev_tx64 IS NULL AND tx32 IS NOT NULL AND prev_tx32 IS NOT NULL
				              AND prev_tx32 >= 3865470566 AND tx32 <= 429496729 THEN 4294967296 - prev_tx32 + tx32
				         ELSE NULL
				       END AS tx_delta
				FROM ordered
			)
			SELECT time, speed_bps, rx_delta, tx_delta,
			       rx_errors, prev_rx_errors, tx_errors, prev_tx_errors,
			       rx_discards, prev_rx_discards, tx_discards, prev_tx_discards,
			       elapsed_seconds
			FROM deltas
			ORDER BY time
		`, address, ifIndex, minutes)
		if err != nil {
			jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "interface history query failed"})
			return
		}
		defer rows.Close()

		response := InterfaceHistoryResponse{IfIndex: ifIndex, IfDescr: descr, Minutes: minutes, Points: []InterfaceHistoryPoint{}}
		for rows.Next() {
			var point InterfaceHistoryPoint
			var at time.Time
			var speed *int64
			var rxDelta, txDelta *float64
			var rxErrors, prevRxErrors, txErrors, prevTxErrors, rxDiscards, prevRxDiscards, txDiscards, prevTxDiscards *float64
			var elapsed *float64
			if err := rows.Scan(&at, &speed, &rxDelta, &txDelta,
				&rxErrors, &prevRxErrors, &txErrors, &prevTxErrors,
				&rxDiscards, &prevRxDiscards, &txDiscards, &prevTxDiscards, &elapsed); err != nil {
				jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "interface history row scan failed"})
				return
			}
			point.Time = at.UTC().Format(time.RFC3339)
			if elapsed != nil && rxDelta != nil && *elapsed >= 1 && *elapsed <= 300 {
				rxBps := *rxDelta * 8 / *elapsed
				point.RxBps = &rxBps
				if speed != nil && *speed > 0 {
					util := 100 * rxBps / float64(*speed)
					point.RxUtilPct = &util
				}
			}
			if elapsed != nil && txDelta != nil && *elapsed >= 1 && *elapsed <= 300 {
				txBps := *txDelta * 8 / *elapsed
				point.TxBps = &txBps
				if speed != nil && *speed > 0 {
					util := 100 * txBps / float64(*speed)
					point.TxUtilPct = &util
				}
			}
			if rxErrors != nil && prevRxErrors != nil && *rxErrors >= *prevRxErrors {
				delta := int64(*rxErrors - *prevRxErrors)
				point.RxErrors = &delta
			}
			if txErrors != nil && prevTxErrors != nil && *txErrors >= *prevTxErrors {
				delta := int64(*txErrors - *prevTxErrors)
				point.TxErrors = &delta
			}
			if rxDiscards != nil && prevRxDiscards != nil && *rxDiscards >= *prevRxDiscards {
				delta := int64(*rxDiscards - *prevRxDiscards)
				point.RxDiscards = &delta
			}
			if txDiscards != nil && prevTxDiscards != nil && *txDiscards >= *prevTxDiscards {
				delta := int64(*txDiscards - *prevTxDiscards)
				point.TxDiscards = &delta
			}
			response.Points = append(response.Points, point)
		}
		writeJSON(w, http.StatusOK, response)
	}
}

// ============================================================================
// RESOLVE ALARM HANDLER — POST /api/v1/alarms/{id}/resolve
// Manually resolves an alarm row by its database ID.
// ============================================================================

func ResolveAlarmHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		idStr := r.PathValue("id")
		if idStr == "" {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "alarm ID required"})
			return
		}

		// Parse optional resolution note from body.
		var body struct {
			Note string `json:"note"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)

		tag, err := database.Pool.Exec(ctx, `
			UPDATE network_events
			SET resolved = TRUE, resolved_at = NOW(), resolution_note = NULLIF($2, '')
			WHERE id = $1 AND resolved = FALSE
		`, idStr, body.Note)
		if err != nil {
			jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "resolve query failed"})
			return
		}
		if tag.RowsAffected() == 0 {
			jsonResponse(w, http.StatusNotFound, map[string]string{"error": "alarm not found or already resolved"})
			return
		}

		jsonResponse(w, http.StatusOK, map[string]string{"status": "resolved"})
	}
}

func alarmActor(r *http.Request) string {
	if sess, ok := r.Context().Value(sessionContextKey{}).(session); ok && sess.Actor != "" {
		return sess.Actor
	}
	return "unknown"
}

// AcknowledgeAlarmHandler records that an operator has reviewed an unresolved alarm.
func AcknowledgeAlarmHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := r.PathValue("id")
		if idStr == "" {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "alarm ID required"})
			return
		}
		var body struct {
			Note string `json:"note"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		actor := alarmActor(r)
		tag, err := database.Pool.Exec(r.Context(), `
			UPDATE network_events
			SET acknowledged = TRUE, acknowledged_at = NOW(), acknowledged_by = $2
			WHERE id = $1 AND resolved = FALSE
		`, idStr, actor)
		if err != nil {
			jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "acknowledge query failed"})
			return
		}
		if tag.RowsAffected() == 0 {
			jsonResponse(w, http.StatusNotFound, map[string]string{"error": "alarm not found or already resolved"})
			return
		}
		jsonResponse(w, http.StatusOK, map[string]string{"status": "acknowledged"})
	}
}

// SuppressAlarmHandler hides an unresolved alarm from active views until the requested expiry.
func SuppressAlarmHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := r.PathValue("id")
		if idStr == "" {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "alarm ID required"})
			return
		}
		var body struct {
			Minutes int    `json:"minutes"`
			Reason  string `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid suppression request"})
			return
		}
		if body.Minutes < 1 || body.Minutes > 10080 {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "minutes must be between 1 and 10080"})
			return
		}
		if len(body.Reason) > 500 {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "reason must be 500 characters or fewer"})
			return
		}
		tag, err := database.Pool.Exec(r.Context(), `
			UPDATE network_events
			SET suppressed_until = NOW() + ($2 * INTERVAL '1 minute'),
			    suppression_reason = NULLIF($3, '')
			WHERE id = $1 AND resolved = FALSE
		`, idStr, body.Minutes, body.Reason)
		if err != nil {
			jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "suppression query failed"})
			return
		}
		if tag.RowsAffected() == 0 {
			jsonResponse(w, http.StatusNotFound, map[string]string{"error": "alarm not found or already resolved"})
			return
		}
		jsonResponse(w, http.StatusOK, map[string]string{"status": "suppressed"})
	}
}
