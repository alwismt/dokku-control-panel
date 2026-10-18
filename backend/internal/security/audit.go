package security

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"time"
)

type Actor struct{ ID, Email string }
type AuditInput struct {
	Event   string
	Actor   *Actor
	IP      string
	Result  string
	Message string
	Details map[string]any
}

func AuditSecurity(ctx context.Context, db *sql.DB, in AuditInput) {
	details := map[string]any{}
	for k, v := range in.Details {
		details[k] = v
	}
	if in.IP != "" {
		details["ip"] = in.IP
	}
	line := map[string]any{"ts": time.Now().UTC().Format(time.RFC3339), "type": "security", "event": in.Event, "result": in.Result, "message": RedactSecretsInText(in.Message), "details": SanitizeMetadata(details)}
	if in.Actor != nil {
		line["actor"] = in.Actor.Email
	}
	b, _ := json.Marshal(line)
	log.Print(string(b))
	if db == nil {
		return
	}
	id := NewID()
	meta := SerializeMetadata(details)
	var userID, userEmail any
	if in.Actor != nil {
		userID = in.Actor.ID
		userEmail = in.Actor.Email
	}
	_, _ = db.ExecContext(ctx, `INSERT INTO activity_logs (id, action, resource_type, user_id, user_email, result, message, metadata) VALUES (?, ?, 'security', ?, ?, ?, ?, ?)`, id, in.Event, userID, userEmail, in.Result, RedactSecretsInText(in.Message), metaValue(meta))
}
func metaValue(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}
