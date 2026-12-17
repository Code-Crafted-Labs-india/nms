package handlers

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"nms-middleware/db"
)

func DiscoveryGroupsHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			items := []map[string]any{}
			rules, err := database.Pool.Query(r.Context(), `SELECT id,name,cidr,snmp_community,snmp_version,enabled,created_by FROM discovery_rules`)
			if err == nil {
				defer rules.Close()
				for rules.Next() {
					var id int64
					var name, cidr, community, version, created string
					var enabled bool
					if rules.Scan(&id, &name, &cidr, &community, &version, &enabled, &created) == nil {
						items = append(items, map[string]any{"kind": "rule", "id": id, "name": name, "cidr": cidr, "community": community, "version": version, "enabled": enabled, "createdBy": created})
					}
				}
			}
			groups, err := database.Pool.Query(r.Context(), `SELECT id,name,match_field,match_value,created_by FROM dynamic_groups`)
			if err == nil {
				defer groups.Close()
				for groups.Next() {
					var id int64
					var name, field, value, created string
					if groups.Scan(&id, &name, &field, &value, &created) == nil {
						items = append(items, map[string]any{"kind": "group", "id": id, "name": name, "matchField": field, "matchValue": value, "createdBy": created})
					}
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items})
		case http.MethodPost:
			var body struct {
				Kind, Name, CIDR, Community, Version, MatchField, MatchValue string
				Enabled                                                      *bool
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid discovery/group request"})
				return
			}
			body.Kind = strings.ToLower(strings.TrimSpace(body.Kind))
			body.Name = strings.TrimSpace(body.Name)
			actor := alarmActor(r)
			if body.Name == "" {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
				return
			}
			if body.Kind == "rule" {
				if _, _, err := net.ParseCIDR(strings.TrimSpace(body.CIDR)); err != nil {
					jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "valid CIDR is required"})
					return
				}
				enabled := true
				if body.Enabled != nil {
					enabled = *body.Enabled
				}
				if body.Community == "" {
					body.Community = "public"
				}
				if body.Version == "" {
					body.Version = "v2c"
				}
				_, err := database.Pool.Exec(r.Context(), `INSERT INTO discovery_rules(name,cidr,snmp_community,snmp_version,enabled,created_by) VALUES($1,$2,$3,$4,$5,$6)`, body.Name, body.CIDR, body.Community, body.Version, enabled, actor)
				if err != nil {
					jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "could not create discovery rule"})
					return
				}
			} else if body.Kind == "group" {
				if body.MatchField == "" || body.MatchValue == "" {
					jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "matchField and matchValue are required"})
					return
				}
				_, err := database.Pool.Exec(r.Context(), `INSERT INTO dynamic_groups(name,match_field,match_value,created_by) VALUES($1,$2,$3,$4)`, body.Name, body.MatchField, body.MatchValue, actor)
				if err != nil {
					jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "could not create dynamic group"})
					return
				}
			} else {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "kind must be rule or group"})
				return
			}
			jsonResponse(w, http.StatusCreated, map[string]string{"status": "created"})
		default:
			jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}
}

func InventoryReportHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := database.Pool.Query(r.Context(), `
			SELECT hostname,ip_address::text,COALESCE(device_type,''),COALESCE(location,''),
			       COALESCE(asset_tag,''),COALESCE(serial_number,''),COALESCE(cpu_model,''),
			       COALESCE(firmware_version,''),is_monitored
			FROM devices ORDER BY hostname
		`)
		if err != nil {
			jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "report query failed"})
			return
		}
		defer rows.Close()
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", "attachment; filename=\"nms-inventory.csv\"")
		writer := csv.NewWriter(w)
		_ = writer.Write([]string{"hostname", "ip_address", "device_type", "location", "asset_tag", "serial_number", "cpu_model", "firmware_version", "is_monitored"})
		for rows.Next() {
			var hostname, ipAddress, deviceType, location, assetTag, serial, cpu, firmware string
			var monitored bool
			if rows.Scan(&hostname, &ipAddress, &deviceType, &location, &assetTag, &serial, &cpu, &firmware, &monitored) == nil {
				_ = writer.Write([]string{hostname, ipAddress, deviceType, location, assetTag, serial, cpu, firmware, strconv.FormatBool(monitored)})
			}
		}
		writer.Flush()
	}
}

func DashboardLayoutsHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor := alarmActor(r)
		name := strings.TrimSpace(r.URL.Query().Get("name"))
		if name == "" {
			name = "default"
		}
		switch r.Method {
		case http.MethodGet:
			var raw []byte
			err := database.Pool.QueryRow(r.Context(), `SELECT layout_json::text FROM dashboard_layouts WHERE owner_name=$1 AND name=$2`, actor, name).Scan(&raw)
			if errors.Is(err, pgx.ErrNoRows) {
				writeJSON(w, http.StatusOK, map[string]any{"name": name, "widgets": []any{}})
				return
			}
			if err != nil {
				jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "could not load dashboard layout"})
				return
			}
			var widgets any
			if json.Unmarshal(raw, &widgets) != nil {
				widgets = []any{}
			}
			writeJSON(w, http.StatusOK, map[string]any{"name": name, "widgets": widgets})
		case http.MethodPut:
			var body struct {
				Widgets []any `json:"widgets"`
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid dashboard layout"})
				return
			}
			encoded, err := json.Marshal(body.Widgets)
			if err != nil {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid widgets"})
				return
			}
			_, err = database.Pool.Exec(r.Context(), `
				INSERT INTO dashboard_layouts(owner_name,name,layout_json,updated_at)
				VALUES($1,$2,$3::jsonb,NOW())
				ON CONFLICT(owner_name,name) DO UPDATE SET layout_json=EXCLUDED.layout_json,updated_at=NOW()
			`, actor, name, encoded)
			if err != nil {
				jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "could not save dashboard layout"})
				return
			}
			jsonResponse(w, http.StatusOK, map[string]string{"status": "saved"})
		default:
			jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}
}

func ConfigurationArchivesHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			rows, err := database.Pool.Query(r.Context(), `
				SELECT c.id,c.device_id,d.hostname,c.source,c.size_bytes,COALESCE(c.checksum,''),
				       COALESCE(c.firmware_version,''),c.content_encrypted,c.created_by,
				       to_char(c.captured_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"')
				FROM configuration_archives c JOIN devices d ON d.id=c.device_id
				ORDER BY c.captured_at DESC LIMIT 200
			`)
			if err != nil {
				jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "archive query failed"})
				return
			}
			defer rows.Close()
			items := []map[string]any{}
			for rows.Next() {
				var id, deviceID, size int64
				var hostname, source, checksum, firmware, created, captured string
				var encrypted bool
				if rows.Scan(&id, &deviceID, &hostname, &source, &size, &checksum, &firmware, &encrypted, &created, &captured) == nil {
					items = append(items, map[string]any{"id": id, "deviceId": deviceID, "hostname": hostname, "source": source, "sizeBytes": size, "checksum": checksum, "firmwareVersion": firmware, "encrypted": encrypted, "createdBy": created, "capturedAt": captured})
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{"archives": items})
		case http.MethodPost:
			var body struct {
				DeviceID                                   int `json:"deviceId"`
				Source, Content, Checksum, FirmwareVersion string
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid archive"})
				return
			}
			if body.DeviceID < 1 {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "deviceId is required"})
				return
			}
			if len(body.Content) > 10<<20 {
				jsonResponse(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "archive exceeds 10 MB"})
				return
			}
			if body.Source == "" {
				body.Source = "manual"
			}
			_, err := database.Pool.Exec(r.Context(), `
				INSERT INTO configuration_archives(device_id,source,size_bytes,checksum,firmware_version,content_encrypted,content,created_by)
				VALUES($1,$2,$3,NULLIF($4,''),NULLIF($5,''),FALSE,$6,$7)
			`, body.DeviceID, body.Source, len(body.Content), body.Checksum, body.FirmwareVersion, body.Content, alarmActor(r))
			if err != nil {
				jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "could not store configuration archive"})
				return
			}
			jsonResponse(w, http.StatusCreated, map[string]string{"status": "archived"})
		default:
			jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}
}

func FirmwareImagesHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			rows, err := database.Pool.Query(r.Context(), `
				SELECT id,vendor,model,firmware_version,COALESCE(image_uri,''),COALESCE(checksum,''),
				       approved,created_by,to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"')
				FROM firmware_images ORDER BY created_at DESC
			`)
			if err != nil {
				jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "firmware query failed"})
				return
			}
			defer rows.Close()
			items := []map[string]any{}
			for rows.Next() {
				var id int64
				var vendor, model, firmware, image, checksum, created, createdAt string
				var approved bool
				if rows.Scan(&id, &vendor, &model, &firmware, &image, &checksum, &approved, &created, &createdAt) == nil {
					items = append(items, map[string]any{"id": id, "vendor": vendor, "model": model, "firmwareVersion": firmware, "imageUri": image, "checksum": checksum, "approved": approved, "createdBy": created, "createdAt": createdAt})
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{"images": items})
		case http.MethodPost:
			var body struct {
				Vendor, Model, FirmwareVersion, ImageURI, Checksum string
				Approved                                           bool
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid firmware image"})
				return
			}
			if strings.TrimSpace(body.Vendor) == "" || strings.TrimSpace(body.Model) == "" || strings.TrimSpace(body.FirmwareVersion) == "" {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "vendor, model, and firmwareVersion are required"})
				return
			}
			_, err := database.Pool.Exec(r.Context(), `
				INSERT INTO firmware_images(vendor,model,firmware_version,image_uri,checksum,approved,created_by)
				VALUES($1,$2,$3,NULLIF($4,''),NULLIF($5,''),$6,$7)
			`, body.Vendor, body.Model, body.FirmwareVersion, body.ImageURI, body.Checksum, body.Approved, alarmActor(r))
			if err != nil {
				jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "could not store firmware image"})
				return
			}
			jsonResponse(w, http.StatusCreated, map[string]string{"status": "created"})
		default:
			jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}
}

func FlowHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			var body struct {
				DeviceID                                    int `json:"deviceId"`
				SourceAddress, DestinationAddress, Protocol string
				SourcePort, DestinationPort                 int
				Bytes, Packets                              int64
			}
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body) != nil {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid flow sample"})
				return
			}
			_, err := database.Pool.Exec(r.Context(), `
				INSERT INTO flow_samples(time,device_id,source_address,destination_address,source_port,destination_port,protocol,bytes,packets)
				VALUES(NOW(),NULLIF($1,0),NULLIF($2,'')::inet,NULLIF($3,'')::inet,$4,$5,NULLIF($6,''),$7,$8)
			`, body.DeviceID, body.SourceAddress, body.DestinationAddress, body.SourcePort, body.DestinationPort, body.Protocol, body.Bytes, body.Packets)
			if err != nil {
				jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "could not store flow sample"})
				return
			}
			jsonResponse(w, http.StatusAccepted, map[string]string{"status": "accepted"})
		case http.MethodGet:
			rows, err := database.Pool.Query(r.Context(), `
				SELECT COALESCE(d.hostname,'Unknown'),COALESCE(source_address::text,''),COALESCE(destination_address::text,''),
				       COALESCE(protocol,''),SUM(bytes),SUM(packets)
				FROM flow_samples f LEFT JOIN devices d ON d.id=f.device_id
				WHERE f.time>=NOW()-INTERVAL '24 hours'
				GROUP BY d.hostname,source_address,destination_address,protocol
				ORDER BY SUM(bytes) DESC LIMIT 100
			`)
			if err != nil {
				jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "flow query failed"})
				return
			}
			defer rows.Close()
			items := []map[string]any{}
			for rows.Next() {
				var device, source, destination, protocol string
				var bytes, packets int64
				if rows.Scan(&device, &source, &destination, &protocol, &bytes, &packets) == nil {
					items = append(items, map[string]any{"device": device, "source": source, "destination": destination, "protocol": protocol, "bytes": bytes, "packets": packets})
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{"topTalkers": items})
		default:
			jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}
}
