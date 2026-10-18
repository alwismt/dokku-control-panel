package services

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

type OperationJobs struct {
	DB   *sql.DB
	Exec *executor.Executor
	mu   sync.Mutex
	live map[string]bool
}

type OperationJob struct {
	ID             string  `json:"id"`
	ServerID       string  `json:"serverId"`
	Kind           string  `json:"kind"`
	Plugin         *string `json:"plugin"`
	ResourceName   string  `json:"resourceName"`
	Status         string  `json:"status"`
	Phase          string  `json:"phase"`
	Logs           string  `json:"logs"`
	Error          *string `json:"error"`
	RedirectTo     string  `json:"redirectTo"`
	CreatedBy      *string `json:"createdBy"`
	CreatedAt      string  `json:"createdAt"`
	UpdatedAt      string  `json:"updatedAt"`
	FinishedAt     *string `json:"finishedAt"`
	Live           bool    `json:"live"`
	SuccessMessage string  `json:"successMessage"`
}

func NewOperationJobs(db *sql.DB, exec *executor.Executor) *OperationJobs {
	return &OperationJobs{DB: db, Exec: exec, live: map[string]bool{}}
}

func (o *OperationJobs) Start(ctx context.Context, kind, plugin, resourceName, redirectTo string, actor *Actor) (string, error) {
	id := security.NewID()
	now := time.Now().UnixMilli()
	serverID := serverctx.ServerID(ctx)
	var pluginPtr *string
	if plugin != "" {
		pluginPtr = &plugin
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	_, err := o.DB.ExecContext(ctx, `INSERT INTO operation_jobs (id, server_id, kind, plugin, resource_name, status, phase, logs, redirect_to, created_by, created_at, updated_at)
		VALUES (?,?,?,?,?,'queued','queued','',?,?,?,?)`,
		id, serverID, kind, pluginPtr, resourceName, redirectTo, actorID(actor), now, now)
	if err != nil {
		return "", err
	}
	o.live[id] = true
	go o.run(id, serverID, kind, plugin, resourceName, actor)
	return id, nil
}

func (o *OperationJobs) run(id, serverID, kind, plugin, name string, actor *Actor) {
	defer func() { o.mu.Lock(); delete(o.live, id); o.mu.Unlock() }()
	ctx := serverctx.WithServerID(context.Background(), serverID)
	o.set(ctx, id, "running", "starting", "", nil)
	meta := executor.RequestMeta{RequestID: id, ServerID: serverID}
	if actor != nil {
		meta.Actor = actor.Email
	}
	var logErr error
	var logMu sync.Mutex
	appendLog := func(line string) {
		logMu.Lock()
		defer logMu.Unlock()
		line = security.RedactSecretsInText(security.StripANSI(line))
		_, err := o.DB.ExecContext(ctx, `UPDATE operation_jobs SET logs = substr(logs || ?, -20000), updated_at=? WHERE id=?`, line, time.Now().UnixMilli(), id)
		if err != nil {
			logErr = err
		}
	}
	progress := security.NewLogRedactor(appendLog)
	stream := func(op, phase string, args map[string]any) error {
		o.set(ctx, id, "running", phase, "", nil)
		done := make(chan executor.StreamEnd, 1)
		handle, err := o.Exec.OpenStream(op, args, executor.StreamHandlers{
			OnData: func(c executor.StreamChunk) { progress.Write(c.Stream, c.Data) },
			OnEnd:  func(end executor.StreamEnd) { done <- end },
		}, meta)
		if err != nil {
			return err
		}
		end := <-done
		handle.Close()
		progress.Flush()
		if end.Reason == "exit" && end.ExitCode != nil && *end.ExitCode == 0 {
			return nil
		}
		if end.Error != "" {
			return fmt.Errorf("%s", end.Error)
		}
		if end.Reason == "timeout" {
			return fmt.Errorf("Operation %s timed out", op)
		}
		if end.ExitCode != nil {
			return fmt.Errorf("Operation %s failed (exit %d)", op, *end.ExitCode)
		}
		return fmt.Errorf("Operation %s ended before completion (%s)", op, end.Reason)
	}
	var err error
	switch kind {
	case "app.create":
		err = stream("apps.create", "creating_app", map[string]any{"app": name})
	case "app.destroy":
		err = stream("apps.destroy", "destroying_app", map[string]any{"app": name})
	case "service.destroy":
		err = stream("service.destroy", "destroying_service", map[string]any{"plugin": plugin, "name": name})
	case "service.provision":
		o.set(ctx, id, "running", "creating_service", "", nil)
		var res executor.ExecResult
		res, err = o.Exec.Execute(ctx, "service.create", map[string]any{"plugin": plugin, "name": name}, meta)
		appendLog(res.Stdout + res.Stderr)
		if err == nil && !res.Ok {
			err = dokku.FailureToError("service.create", dokku.ExecResult{Ok: res.Ok, ExitCode: res.ExitCode, Stdout: res.Stdout, Stderr: res.Stderr, TimedOut: res.TimedOut, Truncated: res.Truncated})
		}
	default:
		err = fmt.Errorf("Unknown job kind")
	}
	if err == nil {
		err = logErr
	}
	if err != nil {
		msg := security.SafeErrorMessage(err, "Operation failed")
		appendLog("\n ! " + msg + "\n")
		o.set(ctx, id, "error", "failed", "", &msg)
		LogActivity(ctx, o.DB, ActivityInput{Action: kind, ResourceType: "operation", ResourceName: name, Actor: actor, Result: "error", Message: msg})
	} else {
		o.set(ctx, id, "success", "done", "", nil)
		LogActivity(ctx, o.DB, ActivityInput{Action: kind, ResourceType: "operation", ResourceName: name, Actor: actor, Result: "success"})
	}
}

func (o *OperationJobs) set(ctx context.Context, id, status, phase, _ string, errMsg *string) {
	now := time.Now().UnixMilli()
	if status == "success" || status == "error" {
		_, _ = o.DB.ExecContext(ctx, `UPDATE operation_jobs SET status=?, phase=?, error=?, updated_at=?, finished_at=? WHERE id=?`, status, phase, errMsg, now, now, id)
		return
	}
	_, _ = o.DB.ExecContext(ctx, `UPDATE operation_jobs SET status=?, phase=?, updated_at=? WHERE id=?`, status, phase, now, id)
}

func (o *OperationJobs) Get(ctx context.Context, id string) (*OperationJob, error) {
	var j OperationJob
	var plugin, errMsg, createdBy sql.NullString
	var created, updated int64
	var finished sql.NullInt64
	err := o.DB.QueryRowContext(ctx, `SELECT id, server_id, kind, plugin, resource_name, status, phase, logs, error, redirect_to, created_by, created_at, updated_at, finished_at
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
	o.mu.Lock()
	j.Live = o.live[id]
	o.mu.Unlock()
	if !j.Live && (j.Status == "queued" || j.Status == "running") {
		msg := "Server process restarted during the operation. Check Dokku before retrying."
		now := time.Now().UnixMilli()
		_, err := o.DB.ExecContext(ctx, `UPDATE operation_jobs SET status='error', phase='failed', error=?, updated_at=?, finished_at=? WHERE id=? AND status IN ('queued','running')`, msg, now, now, id)
		if err != nil {
			return nil, err
		}
		return o.Get(ctx, id)
	}
	switch j.Kind {
	case "app.create":
		j.SuccessMessage = "Application created"
	case "app.destroy":
		j.SuccessMessage = "Application destroyed"
	case "service.provision":
		j.SuccessMessage = "Service provisioned"
	case "service.destroy":
		j.SuccessMessage = "Service destroyed"
	default:
		j.SuccessMessage = "Done"
	}
	return &j, nil
}

func (o *OperationJobs) ListActive(ctx context.Context, serverID string) ([]OperationJob, error) {
	rows, err := o.DB.QueryContext(ctx, `SELECT id FROM operation_jobs WHERE server_id=? AND status IN ('queued','running') ORDER BY created_at DESC LIMIT 50`, serverID)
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
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Release the sole SQLite connection before querying/updating individual jobs.
	rows.Close()
	out := []OperationJob{}
	for _, id := range ids {
		j, err := o.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if j.Status == "queued" || j.Status == "running" {
			out = append(out, *j)
		}
	}
	return out, nil
}
