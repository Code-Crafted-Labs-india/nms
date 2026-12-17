package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"nms-middleware/db"
)

func TrapEventHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		var body struct {
			Device    string `json:"device"`
			Severity  string `json:"severity"`
			EventType string `json:"eventType"`
			Message   string `json:"message"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid trap event"})
			return
		}
		body.Device = strings.TrimSpace(body.Device)
		body.Severity = strings.ToUpper(strings.TrimSpace(body.Severity))
		body.EventType = strings.TrimSpace(body.EventType)
		body.Message = strings.TrimSpace(body.Message)
		if body.Device == "" || body.EventType == "" || body.Message == "" {
			jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "device, eventType, and message are required"})
			return
		}
		if body.Severity != "INFO" && body.Severity != "WARNING" && body.Severity != "CRITICAL" {
			body.Severity = "WARNING"
		}
		var deviceID *int
		var id int
		_ = database.Pool.QueryRow(r.Context(), `SELECT id FROM devices WHERE hostname=$1 OR ip_address::text=$1 LIMIT 1`, body.Device).Scan(&id)
		if id > 0 {
			deviceID = &id
		}
		alarmID := 100
		switch body.Severity {
		case "CRITICAL":
			alarmID = 101
		case "INFO":
			alarmID = 102
		}
		_, err := database.Pool.Exec(r.Context(), `
			INSERT INTO network_events(time,device_id,alarm_id,event_type,severity,message,resolved,source,source_payload)
			VALUES(NOW(),$1,$2,$3,$4,$5,FALSE,'trap',$6)
		`, deviceID, alarmID, body.EventType, body.Severity, body.Message, body.Message)
		if err != nil {
			jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "could not store trap event"})
			return
		}
		jsonResponse(w, http.StatusAccepted, map[string]string{"status": "accepted"})
	}
}
