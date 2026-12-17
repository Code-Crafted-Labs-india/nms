package handlers

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"nms-middleware/db"
)

type notificationPolicyView struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Enabled        bool   `json:"enabled"`
	SeverityFilter string `json:"severityFilter"`
	TargetType     string `json:"targetType"`
	Target         string `json:"target"`
	CreatedBy      string `json:"createdBy"`
	CreatedAt      string `json:"createdAt"`
}

func NotificationsHandler(database *db.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			rows, err := database.Pool.Query(r.Context(), `
				SELECT id,name,enabled,severity_filter,target_type,target,created_by,
				       to_char(created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"')
				FROM notification_policies ORDER BY created_at DESC
			`)
			if err != nil {
				jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "notification policy query failed"})
				return
			}
			defer rows.Close()
			policies := []notificationPolicyView{}
			for rows.Next() {
				var item notificationPolicyView
				if err := rows.Scan(&item.ID, &item.Name, &item.Enabled, &item.SeverityFilter, &item.TargetType, &item.Target, &item.CreatedBy, &item.CreatedAt); err == nil {
					policies = append(policies, item)
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{"policies": policies})
		case http.MethodPost:
			var body struct {
				Name           string `json:"name"`
				Enabled        *bool  `json:"enabled"`
				SeverityFilter string `json:"severityFilter"`
				TargetType     string `json:"targetType"`
				Target         string `json:"target"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid notification policy"})
				return
			}
			body.Name = strings.TrimSpace(body.Name)
			body.SeverityFilter = strings.ToUpper(strings.TrimSpace(body.SeverityFilter))
			body.TargetType = strings.ToLower(strings.TrimSpace(body.TargetType))
			body.Target = strings.TrimSpace(body.Target)
			if body.Name == "" || len(body.Name) > 255 {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "name must be 1 to 255 characters"})
				return
			}
			if body.SeverityFilter == "" {
				body.SeverityFilter = "ALL"
			}
			if body.SeverityFilter != "ALL" && body.SeverityFilter != "INFO" && body.SeverityFilter != "WARNING" && body.SeverityFilter != "CRITICAL" {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "invalid severity filter"})
				return
			}
			if body.TargetType != "webhook" && body.TargetType != "email" {
				jsonResponse(w, http.StatusUnprocessableEntity, map[string]string{"error": "targetType must be webhook or email"})
				return
			}
			if body.Target == "" {
				jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "target is required"})
				return
			}
			if body.TargetType == "webhook" {
				u, err := url.ParseRequestURI(body.Target)
				if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
					jsonResponse(w, http.StatusBadRequest, map[string]string{"error": "webhook target must be an HTTP or HTTPS URL"})
					return
				}
			}
			enabled := true
			if body.Enabled != nil {
				enabled = *body.Enabled
			}
			actor := alarmActor(r)
			var id int64
			err := database.Pool.QueryRow(r.Context(), `
				INSERT INTO notification_policies(name,enabled,severity_filter,target_type,target,created_by)
				VALUES($1,$2,$3,$4,$5,$6) RETURNING id
			`, body.Name, enabled, body.SeverityFilter, body.TargetType, body.Target, actor).Scan(&id)
			if err != nil {
				jsonResponse(w, http.StatusInternalServerError, map[string]string{"error": "could not create notification policy"})
				return
			}
			jsonResponse(w, http.StatusCreated, map[string]string{"status": "created", "id": strconv.FormatInt(id, 10)})
		default:
			jsonResponse(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	}
}
