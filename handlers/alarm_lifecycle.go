package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"nms-middleware/db"
)

func AssignAlarmHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		idStr := r.PathValue("id")
		var body struct {
			Assignee string `json:"assignee"`
		}
		if idStr == "" {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "alarm ID required"})
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid assignment request"})
			return
		}
		body.Assignee = strings.TrimSpace(body.Assignee)
		if body.Assignee == "" || len(body.Assignee) > 255 {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "assignee must be 1 to 255 characters"})
			return
		}
		actor := alarmActor(r)
		tag, err := database.Pool.Exec(r.Context(), `
			UPDATE network_events
			SET assigned_to=$2, assigned_at=NOW(), assigned_by=$3
			WHERE id=$1 AND resolved=FALSE
		`, idStr, body.Assignee, actor)
		if err != nil {
			jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "assignment query failed"})
			return
		}
		if tag.RowsAffected() == 0 {
			jsonResponse(w, http.StatusNotFound, map[string]string{"error": "alarm not found or already resolved"})
			return
		}
		jsonResponse(w, http.StatusOK, map[string]string{"status": "assigned"})
	}
}

type maintenanceWindowView struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	DeviceID  *int   `json:"deviceId"`
	Hostname  string `json:"hostname"`
	StartsAt  string `json:"startsAt"`
	EndsAt    string `json:"endsAt"`
	Reason    string `json:"reason"`
	CreatedBy string `json:"createdBy"`
}

func MaintenanceWindowsHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			rows, err := database.Pool.Query(r.Context(), `
				SELECT w.id, w.name, w.device_id, COALESCE(d.hostname, ''),
				       to_char(w.starts_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"'),
				       to_char(w.ends_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"'),
				       COALESCE(w.reason,''), w.created_by
				FROM alarm_maintenance_windows w
				LEFT JOIN devices d ON d.id=w.device_id
				WHERE w.ends_at >= NOW()
				ORDER BY w.starts_at DESC
			`)
			if err != nil {
				jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "maintenance window query failed"})
				return
			}
			defer rows.Close()
			view := []maintenanceWindowView{}
			for rows.Next() {
				var item maintenanceWindowView
				if err := rows.Scan(&item.ID, &item.Name, &item.DeviceID, &item.Hostname, &item.StartsAt, &item.EndsAt, &item.Reason, &item.CreatedBy); err == nil {
					view = append(view, item)
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{"windows": view})
		case http.MethodPost:
			var body struct {
				Name     string `json:"name"`
				DeviceID *int   `json:"deviceId"`
				StartsAt string `json:"startsAt"`
				EndsAt   string `json:"endsAt"`
				Reason   string `json:"reason"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid maintenance window"})
				return
			}
			body.Name = strings.TrimSpace(body.Name)
			body.Reason = strings.TrimSpace(body.Reason)
			if body.Name == "" || len(body.Name) > 255 {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "name must be 1 to 255 characters"})
				return
			}
			start, err := time.Parse(time.RFC3339, body.StartsAt)
			if err != nil {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "startsAt must be RFC3339"})
				return
			}
			end, err := time.Parse(time.RFC3339, body.EndsAt)
			if err != nil || !end.After(start) {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "endsAt must be after startsAt"})
				return
			}
			if body.DeviceID != nil {
				var exists int
				if err := database.Pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM devices WHERE id=$1`, *body.DeviceID).Scan(&exists); err != nil || exists == 0 {
					jsonResponse(w, http.StatusUnprocessableEntity, map[string]string{"error": "device not found"})
					return
				}
			}
			actor := alarmActor(r)
			var id int64
			err = database.Pool.QueryRow(r.Context(), `
				INSERT INTO alarm_maintenance_windows
					(name, device_id, starts_at, ends_at, reason, created_by)
				VALUES ($1,$2,$3,$4,NULLIF($5,''),$6)
				RETURNING id
			`, body.Name, body.DeviceID, start, end, body.Reason, actor).Scan(&id)
			if err != nil {
				jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "could not create maintenance window"})
				return
			}
			jsonResponse(w, http.StatusCreated, map[string]string{"status": "created", "id": strconv.FormatInt(id, 10)})
		default:
			jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}
}
