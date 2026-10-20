package repo

import (
	"context"
	"database/sql"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/model"
)

type Jobs struct{ db *sql.DB }

func (o *Jobs) ActivePluginSetups(ctx context.Context, serverID, plugin string) ([]string, error) {
	rows, err := o.db.QueryContext(ctx, `SELECT id FROM operation_jobs WHERE server_id=? AND kind='plugin.install' AND plugin=? AND status IN ('queued','running')`, serverID, plugin)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func NewJobs(db *sql.DB) *Jobs { return &Jobs{db: db} }
func (o *Jobs) Get(ctx context.Context, id string) (*model.OperationJob, error) {
	var j model.OperationJob
	var plugin, errMsg, createdBy sql.NullString
	var created, updated int64
	var finished sql.NullInt64
	err := o.db.QueryRowContext(ctx, `SELECT id, server_id, kind, plugin, resource_name, status, phase, logs, error, redirect_to, created_by, created_at, updated_at, finished_at
		FROM operation_jobs WHERE id=?`, id).Scan(
		&j.ID, &j.ServerID, &j.Kind, &plugin, &j.ResourceName, &j.Status, &j.Phase, &j.Logs, &errMsg, &j.RedirectTo, &createdBy, &created, &updated, &finished)
	if err != nil {
		return nil, err
	}
	if plugin.Valid {
		j.Plugin = &plugin.String
	}
	if errMsg.Valid {
		j.Error = &errMsg.String
	}
	if createdBy.Valid {
		j.CreatedBy = &createdBy.String
	}
	j.CreatedAt = time.UnixMilli(created).UTC().Format(time.RFC3339)
	j.UpdatedAt = time.UnixMilli(updated).UTC().Format(time.RFC3339)
	if finished.Valid {
		s := time.UnixMilli(finished.Int64).UTC().Format(time.RFC3339)
		j.FinishedAt = &s
	}
	return &j, nil
}
func (o *Jobs) Insert(ctx context.Context, j model.OperationJob, now int64) error {
	_, err := o.db.ExecContext(ctx, `INSERT INTO operation_jobs (id, server_id, kind, plugin, resource_name, status, phase, logs, redirect_to, created_by, created_at, updated_at) VALUES (?,?,?,?,?,'queued','queued','',?,?,?,?)`, j.ID, j.ServerID, j.Kind, j.Plugin, j.ResourceName, j.RedirectTo, j.CreatedBy, now, now)
	return err
}
func (o *Jobs) AppendLog(ctx context.Context, id, line string) error {
	_, err := o.db.ExecContext(ctx, `UPDATE operation_jobs SET logs = substr(logs || ?, -20000), updated_at=? WHERE id=?`, line, time.Now().UnixMilli(), id)
	return err
}
func (o *Jobs) Set(ctx context.Context, id, status, phase string, errMsg *string) error {
	now := time.Now().UnixMilli()
	if status == "success" || status == "error" {
		_, err := o.db.ExecContext(ctx, `UPDATE operation_jobs SET status=?, phase=?, error=?, updated_at=?, finished_at=? WHERE id=?`, status, phase, errMsg, now, now, id)
		return err
	}
	_, err := o.db.ExecContext(ctx, `UPDATE operation_jobs SET status=?, phase=?, updated_at=? WHERE id=?`, status, phase, now, id)
	return err
}
func (o *Jobs) Recover(ctx context.Context, id, msg string) error {
	now := time.Now().UnixMilli()
	_, err := o.db.ExecContext(ctx, `UPDATE operation_jobs SET status='error', phase='failed', error=?, updated_at=?, finished_at=? WHERE id=? AND status IN ('queued','running')`, msg, now, now, id)
	return err
}
func (o *Jobs) ActiveIDs(ctx context.Context, serverID string) ([]string, error) {
	rows, err := o.db.QueryContext(ctx, `SELECT id FROM operation_jobs WHERE server_id=? AND status IN ('queued','running') ORDER BY created_at DESC LIMIT 50`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
