package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/model"
)

type Applications struct{ db *sql.DB }

func NewApplications(db *sql.DB) *Applications { return &Applications{db: db} }
func (a *Applications) Metadata(ctx context.Context) (map[string]*model.AppMetadata, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT app_name, display_name, description, notes, tags FROM application_metadata`)
	if err != nil {
		return map[string]*model.AppMetadata{}, err
	}
	defer rows.Close()
	out := map[string]*model.AppMetadata{}
	for rows.Next() {
		var name string
		var dn, desc, notes, tags sql.NullString
		if err := rows.Scan(&name, &dn, &desc, &notes, &tags); err != nil {
			return out, err
		}
		m := &model.AppMetadata{Tags: []string{}}
		if dn.Valid {
			m.DisplayName = &dn.String
		}
		if desc.Valid {
			m.Description = &desc.String
		}
		if notes.Valid {
			m.Notes = &notes.String
		}
		if tags.Valid {
			_ = json.Unmarshal([]byte(tags.String), &m.Tags)
		}
		out[name] = m
	}
	return out, nil
}

// MetadataForApp avoids reading metadata for unrelated applications.
func (a *Applications) MetadataForApp(ctx context.Context, name string) (*model.AppMetadata, error) {
	var dn, desc, notes, tags sql.NullString
	err := a.db.QueryRowContext(ctx, `SELECT display_name, description, notes, tags FROM application_metadata WHERE app_name=?`, name).Scan(&dn, &desc, &notes, &tags)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m := &model.AppMetadata{Tags: []string{}}
	if dn.Valid {
		m.DisplayName = &dn.String
	}
	if desc.Valid {
		m.Description = &desc.String
	}
	if notes.Valid {
		m.Notes = &notes.String
	}
	if tags.Valid {
		_ = json.Unmarshal([]byte(tags.String), &m.Tags)
	}
	return m, nil
}

func (a *Applications) ListDeployments(ctx context.Context, name string, limit int) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 5
	}
	rows, err := a.db.QueryContext(ctx, `SELECT id, app_name, status, source, commit_sha, commit_message, triggered_by, started_at, finished_at FROM deployment_history WHERE app_name=? ORDER BY started_at DESC LIMIT ?`, name, limit)
	if err != nil {
		return []map[string]any{}, nil
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, app, status, source string
		var sha, msg, by sql.NullString
		var started int64
		var finished sql.NullInt64
		if err := rows.Scan(&id, &app, &status, &source, &sha, &msg, &by, &started, &finished); err != nil {
			continue
		}
		m := map[string]any{"id": id, "appName": app, "status": status, "source": source, "startedAt": time.UnixMilli(started).UTC().Format(time.RFC3339)}
		if sha.Valid {
			m["commitSha"] = sha.String
		}
		if msg.Valid {
			m["commitMessage"] = msg.String
		}
		if by.Valid {
			m["triggeredBy"] = by.String
		}
		if finished.Valid {
			m["finishedAt"] = time.UnixMilli(finished.Int64).UTC().Format(time.RFC3339)
		}
		out = append(out, m)
	}
	if out == nil {
		out = []map[string]any{}
	}
	return out, nil
}
func (a *Applications) UpsertMetadata(ctx context.Context, name string, input model.AppMetadata, createdBy *string) error {
	tagsJSON, _ := json.Marshal(input.Tags)
	now := time.Now().UnixMilli()
	_, err := a.db.ExecContext(ctx, `INSERT INTO application_metadata (app_name, display_name, description, notes, tags, created_by, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT(app_name) DO UPDATE SET display_name=excluded.display_name, description=excluded.description, notes=excluded.notes, tags=excluded.tags, updated_at=excluded.updated_at`,
		name, input.DisplayName, input.Description, input.Notes, string(tagsJSON), createdBy, now, now)
	return err
}
