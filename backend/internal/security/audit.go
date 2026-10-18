package security

import (
	"context"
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

func AuditSecurity(ctx context.Context, persist func(context.Context, AuditInput) error, in AuditInput) {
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
	if persist == nil {
		return
	}
	in.Message = RedactSecretsInText(in.Message)
	in.Details = SanitizeMetadata(details).(map[string]any)
	_ = persist(ctx, in)
}
