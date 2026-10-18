package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
)

type Activity struct{ db *sql.DB }

func NewActivity(db *sql.DB) *Activity { return &Activity{db: db} }

type ListActivityOptions struct {
	Limit, Offset              int
	ResourceType, ResourceName string
	UserID                     string
}

func (a *Activity) List(ctx context.Context, opt ListActivityOptions) ([]model.ActivityEntry, error) {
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
	rows, err := a.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.ActivityEntry
	for rows.Next() {
		var e model.ActivityEntry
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
		out = []model.ActivityEntry{}
	}
	return out, rows.Err()
}

func (a *Activity) Insert(ctx context.Context, id, action, resourceType string, resourceName, userID, userEmail *string, result string, message, metadata *string, created int64) error {
	_, err := a.db.ExecContext(ctx, `INSERT INTO activity_logs (id, action, resource_type, resource_name, user_id, user_email, result, message, metadata, created_at) VALUES (?,?,?,?,?,?,?,?,?,?)`, id, action, resourceType, resourceName, userID, userEmail, result, message, metadata, created)
	return err
}
func (a *Activity) SecurityAudit(ctx context.Context, in security.AuditInput) error {
	var userID, userEmail any
	if in.Actor != nil {
		userID = in.Actor.ID
		userEmail = in.Actor.Email
	}
	meta := security.SerializeMetadata(in.Details)
	var metadata any
	if meta != nil {
		metadata = *meta
	}
	_, err := a.db.ExecContext(ctx, `INSERT INTO activity_logs (id, action, resource_type, user_id, user_email, result, message, metadata) VALUES (?, ?, 'security', ?, ?, ?, ?, ?)`, security.NewID(), in.Event, userID, userEmail, in.Result, in.Message, metadata)
	return err
}
