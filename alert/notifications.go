package alert

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/smtp"
	"os"
	"strings"
	"time"

	"nms-middleware/db"
)

// StartNotificationEngine queues and sends webhook/email notifications for open alarms.
func StartNotificationEngine(ctx context.Context, database *db.DB, logger *slog.Logger, interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			processNotifications(ctx, database, logger)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func processNotifications(ctx context.Context, database *db.DB, logger *slog.Logger) {
	rows, err := database.Pool.Query(ctx, `
		SELECT p.id,p.target_type,p.target,p.severity_filter,e.id,e.severity,e.event_type,COALESCE(e.message,''),COALESCE(d.hostname,'System')
		FROM notification_policies p
		CROSS JOIN network_events e
		LEFT JOIN devices d ON d.id=e.device_id
		WHERE p.enabled=TRUE
		  AND e.resolved=FALSE
		  AND (e.suppressed_until IS NULL OR e.suppressed_until <= NOW())
		  AND (p.severity_filter='ALL' OR p.severity_filter=e.severity)
		  AND NOT EXISTS (
		    SELECT 1 FROM notification_deliveries n
		    WHERE n.policy_id=p.id AND n.alarm_id=e.id
		      AND n.status IN ('queued','sent')
		  )
	`)
	if err != nil {
		logger.Error("notification candidate query failed", "error", err)
		return
	}
	type candidate struct {
		policyID   int64
		targetType string
		target     string
		alarmID    int64
		severity   string
		eventType  string
		message    string
		device     string
	}
	candidates := []candidate{}
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.policyID, &c.targetType, &c.target, &c.severity, &c.alarmID, &c.severity, &c.eventType, &c.message, &c.device); err == nil {
			candidates = append(candidates, c)
		}
	}
	rows.Close()
	for _, c := range candidates {
		if _, err := database.Pool.Exec(ctx, `
			INSERT INTO notification_deliveries(policy_id,alarm_id,status,attempts)
			VALUES($1,$2,'queued',0)
		`, c.policyID, c.alarmID); err != nil {
			logger.Error("failed to queue notification", "alarm_id", c.alarmID, "error", err)
		}
	}

	deliveries, err := database.Pool.Query(ctx, `
		SELECT n.id,n.policy_id,n.alarm_id,p.target_type,p.target,
		       e.severity,e.event_type,COALESCE(e.message,''),COALESCE(d.hostname,'System')
		FROM notification_deliveries n
		JOIN notification_policies p ON p.id=n.policy_id
		JOIN network_events e ON e.id=n.alarm_id
		LEFT JOIN devices d ON d.id=e.device_id
		WHERE n.status='queued' AND n.attempts<3
		LIMIT 100
	`)
	if err != nil {
		return
	}
	pending := []notificationDelivery{}
	for deliveries.Next() {
		var d notificationDelivery
		if err := deliveries.Scan(&d.id, &d.policyID, &d.alarmID, &d.targetType, &d.target, &d.severity, &d.eventType, &d.message, &d.device); err == nil {
			pending = append(pending, d)
		}
	}
	deliveries.Close()
	for _, d := range pending {
		err := deliverNotification(d)
		if err != nil {
			_, _ = database.Pool.Exec(ctx, `
				UPDATE notification_deliveries
				SET attempts=attempts+1,last_attempt_at=NOW(),
				    status=CASE WHEN attempts+1>=3 THEN 'failed' ELSE 'queued' END,
				    error=$2
				WHERE id=$1
			`, d.id, err.Error())
			logger.Error("notification delivery failed", "delivery_id", d.id, "error", err)
		} else {
			_, _ = database.Pool.Exec(ctx, `
				UPDATE notification_deliveries
				SET attempts=attempts+1,last_attempt_at=NOW(),status='sent',error=NULL
				WHERE id=$1
			`, d.id)
		}
	}
}

type notificationDelivery struct {
	id         int64
	policyID   int64
	alarmID    int64
	targetType string
	target     string
	severity   string
	eventType  string
	message    string
	device     string
}

func deliverNotification(d notificationDelivery) error {
	payload := fmt.Sprintf(`{"alarmId":%d,"severity":"%s","eventType":"%s","device":"%s","message":"%s"}`,
		d.alarmID, escapeJSON(d.severity), escapeJSON(d.eventType), escapeJSON(d.device), escapeJSON(d.message))
	if d.targetType == "webhook" {
		request, err := http.NewRequest(http.MethodPost, d.target, bytes.NewBufferString(payload))
		if err != nil {
			return err
		}
		request.Header.Set("Content-Type", "application/json")
		client := &http.Client{Timeout: 10 * time.Second}
		response, err := client.Do(request)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return fmt.Errorf("webhook status %s", response.Status)
		}
		return nil
	}
	host := os.Getenv("NMS_SMTP_HOST")
	from := os.Getenv("NMS_SMTP_FROM")
	if host == "" || from == "" {
		return fmt.Errorf("SMTP is not configured")
	}
	body := fmt.Sprintf("Subject: NMS %s alarm: %s\r\n\r\nDevice: %s\r\nSeverity: %s\r\nEvent: %s\r\nMessage: %s\r\n",
		d.severity, d.eventType, d.device, d.severity, d.eventType, d.message)
	if err := smtp.SendMail(host, nil, from, []string{d.target}, []byte(body)); err != nil {
		return err
	}
	return nil
}

func escapeJSON(value string) string {
	replacer := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n", "\r", "\\r")
	return replacer.Replace(value)
}
