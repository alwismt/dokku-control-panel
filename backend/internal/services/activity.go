package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/security"
)

type Actor struct {
	ID    string
	Email string
}

var SystemActor = Actor{Email: "system"}

type ActivityInput struct {
	Action       string
	ResourceType string
	ResourceName string
	Actor        *Actor
	Result       string
	Message      string
	Metadata     any
}

type ActivityEntry struct {
	ID           string    `json:"id"`
	Action       string    `json:"action"`
	ResourceType string    `json:"resourceType"`
	ResourceName *string   `json:"resourceName"`
	UserID       *string   `json:"userId"`
	UserEmail    *string   `json:"userEmail"`
	Result       string    `json:"result"`
	Message      *string   `json:"message"`
	Metadata     any       `json:"metadata"`
	CreatedAt    time.Time `json:"createdAt"`
}

func LogActivity(ctx context.Context, db *sql.DB, in ActivityInput) {
	meta := security.SerializeMetadata(in.Metadata)
	var userID, userEmail, resName, msg *string
	if in.Actor != nil {
		if in.Actor.ID != "" {
			userID = &in.Actor.ID
		}
		if in.Actor.Email != "" {
			userEmail = &in.Actor.Email
		}
	}
	if in.ResourceName != "" {
		resName = &in.ResourceName
	}
	if in.Message != "" {
		m := security.SafeErrorMessage(nil, in.Message)
		if m != "" {
			msg = &m
		}
	}
	_, err := db.ExecContext(ctx, `INSERT INTO activity_logs (id, action, resource_type, resource_name, user_id, user_email, result, message, metadata, created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)`,
		security.NewID(), in.Action, in.ResourceType, resName, userID, userEmail, in.Result, msg, meta, time.Now().UnixMilli())
	if err != nil {
		log.Printf("[activity] failed to persist: %s", security.SafeErrorMessage(err, "error"))
	}
}

func WithActivity[T any](ctx context.Context, db *sql.DB, in ActivityInput, fn func() (T, error)) (T, error) {
	v, err := fn()
	if err != nil {
		in.Result = "error"
		in.Message = security.SafeErrorMessage(err, "error")
		LogActivity(ctx, db, in)
		var zero T
		return zero, err
	}
	in.Result = "success"
	LogActivity(ctx, db, in)
	return v, nil
}

type ListActivityOptions struct {
	Limit, Offset                int
	ResourceType, ResourceName   string
	UserID                       string
}

func ListActivity(ctx context.Context, db *sql.DB, opt ListActivityOptions) ([]ActivityEntry, error) {
	limit := opt.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := opt.Offset
	if offset < 0 {
		offset = 0
	}
	q := `SELECT id, action, resource_type, resource_name, user_id, user_email, result, message, metadata, created_at
		FROM activity_logs WHERE 1=1`
	args := []any{}
	if opt.ResourceType != "" {
		q += ` AND resource_type=?`
		args = append(args, opt.ResourceType)
	}
	if opt.ResourceName != "" {
		q += ` AND resource_name=?`
		args = append(args, opt.ResourceName)
	}
	if opt.UserID != "" {
		q += ` AND user_id=?`
		args = append(args, opt.UserID)
	}
	q += ` ORDER BY created_at DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ActivityEntry
	for rows.Next() {
		var e ActivityEntry
		var resName, userID, userEmail, msg, meta sql.NullString
		var created int64
		if err := rows.Scan(&e.ID, &e.Action, &e.ResourceType, &resName, &userID, &userEmail, &e.Result, &msg, &meta, &created); err != nil {
			return nil, err
		}
		if resName.Valid {
			e.ResourceName = &resName.String
		}
		if userID.Valid {
			e.UserID = &userID.String
		}
		if userEmail.Valid {
			e.UserEmail = &userEmail.String
		}
		if msg.Valid {
			e.Message = &msg.String
		}
		if meta.Valid {
			_ = json.Unmarshal([]byte(meta.String), &e.Metadata)
		}
		e.CreatedAt = time.UnixMilli(created)
		out = append(out, e)
	}
	if out == nil {
		out = []ActivityEntry{}
	}
	return out, rows.Err()
}
