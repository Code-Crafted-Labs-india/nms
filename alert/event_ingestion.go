package alert

import (
	"context"
	"log/slog"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"nms-middleware/db"
)

// StartSyslogEngine listens for bounded syslog UDP messages on loopback by default.
func StartSyslogEngine(ctx context.Context, database *db.DB, logger *slog.Logger) {
	address := os.Getenv("NMS_SYSLOG_BIND")
	if address == "" {
		address = "127.0.0.1:5514"
	}
	go func() {
		conn, err := net.ListenPacket("udp", address)
		if err != nil {
			logger.Error("syslog listener could not start", "address", address, "error", err)
			return
		}
		defer conn.Close()
		_, _ = ctx, logger
		buffer := make([]byte, 8192)
		var mu sync.Mutex
		lastWindow := time.Now()
		count := 0
		for {
			_ = conn.SetReadDeadline(time.Now().Add(time.Second))
			n, _, err := conn.ReadFrom(buffer)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				if ne, ok := err.(net.Error); ok && ne.Timeout() {
					continue
				}
				continue
			}
			mu.Lock()
			if time.Since(lastWindow) > time.Minute {
				count = 0
				lastWindow = time.Now()
			}
			count++
			if count > 1000 {
				mu.Unlock()
				continue
			}
			mu.Unlock()
			if n > 0 {
				ingestSyslog(context.WithoutCancel(ctx), database, string(buffer[:n]))
			}
		}
	}()
}

func ingestSyslog(ctx context.Context, database *db.DB, message string) {
	message = strings.TrimSpace(message)
	if message == "" || len(message) > 4096 {
		return
	}
	severity := "INFO"
	if strings.Contains(strings.ToLower(message), "crit") || strings.Contains(strings.ToLower(message), "emerg") {
		severity = "CRITICAL"
	} else if strings.Contains(strings.ToLower(message), "warn") || strings.Contains(strings.ToLower(message), "err") {
		severity = "WARNING"
	}
	device := ""
	fields := strings.Fields(message)
	if len(fields) > 3 {
		device = fields[3]
	}
	var deviceID *int
	var id int
	if device != "" {
		_ = database.Pool.QueryRow(ctx, `SELECT id FROM devices WHERE hostname=$1 OR ip_address::text=$1 LIMIT 1`, strings.Trim(device, ":")).Scan(&id)
		if id > 0 {
			deviceID = &id
		}
	}
	_, _ = database.Pool.Exec(ctx, `
		INSERT INTO network_events(time,device_id,alarm_id,event_type,severity,message,resolved,source,source_payload)
		VALUES(NOW(),$1,103,'syslog',$2,$3,FALSE,'syslog',$3)
	`, deviceID, severity, message)
}
