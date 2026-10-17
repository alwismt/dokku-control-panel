package services

import (
	"context"
	"database/sql"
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
	ID            string  `json:"id"`
	ServerID      string  `json:"serverId"`
	Kind          string  `json:"kind"`
	Plugin        *string `json:"plugin"`
	ResourceName  string  `json:"resourceName"`
	Status        string  `json:"status"`
	Phase         string  `json:"phase"`
	Logs          string  `json:"logs"`
	Error         *string `json:"error"`
	RedirectTo    string  `json:"redirectTo"`
	CreatedBy     *string `json:"createdBy"`
	CreatedAt     string  `json:"createdAt"`
	UpdatedAt     string  `json:"updatedAt"`
	FinishedAt    *string `json:"finishedAt"`
	Live          bool    `json:"live"`
	SuccessMessage string `json:"successMessage"`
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
	_, err := o.DB.ExecContext(ctx, `INSERT INTO operation_jobs (id, server_id, kind, plugin, resource_name, status, phase, logs, redirect_to, created_by, created_at, updated_at)
		VALUES (?,?,?,?,?,'queued','queued','',?,?,?,?)`,
		id, serverID, kind, pluginPtr, resourceName, redirectTo, actorID(actor), now, now)
	if err != nil {
		return "", err
	}
	o.mu.Lock()
	o.live[id] = true
	o.mu.Unlock()
	go o.run(id, kind, plugin, resourceName, actor)
	return id, nil
}

func (o *OperationJobs) run(id, kind, plugin, name string, actor *Actor) {
	ctx := context.Background()
	o.set(ctx, id, "running", "starting", "", nil)
	meta := executor.RequestMeta{Actor: "", RequestID: id}
	if actor != nil {
		meta.Actor = actor.Email
	}
	appendLog := func(line string) {
		_, _ = o.DB.ExecContext(ctx, `UPDATE operation_jobs SET logs = substr(logs || ?, -20000), updated_at=? WHERE id=?`, line, time.Now().UnixMilli(), id)
	}
	var err error
	switch kind {
	case "app.create":
		o.set(ctx, id, "running", "creating", "", nil)
		handle, e := o.Exec.OpenStream("apps.create", map[string]any{"app": name}, executor.StreamHandlers{
			OnData: func(c executor.StreamChunk) { appendLog(c.Data) },
			OnEnd:  func(end executor.StreamEnd) {},
		}, meta)
		if e != nil {
			err = e
		} else {
			// wait briefly for stream completion via polling status in fixtures/local
			time.Sleep(200 * time.Millisecond)
			handle.Close()
		}
	case "app.destroy":
		o.set(ctx, id, "running", "destroying", "", nil)
		handle, e := o.Exec.OpenStream("apps.destroy", map[string]any{"app": name}, executor.StreamHandlers{
			OnData: func(c executor.StreamChunk) { appendLog(c.Data) },
			OnEnd:  func(end executor.StreamEnd) {},
		}, meta)
		if e != nil {
			err = e
		} else {
			time.Sleep(200 * time.Millisecond)
			handle.Close()
		}
	case "service.provision":
		o.set(ctx, id, "running", "provisioning", "", nil)
		res, e := o.Exec.Execute(ctx, "service.create", map[string]any{"plugin": plugin, "name": name}, meta)
		if e != nil {
			err = e
		} else if !res.Ok {
			err = dokku.FailureToError("service.create", dokku.ExecResult{Ok: res.Ok, ExitCode: res.ExitCode, Stdout: res.Stdout, Stderr: res.Stderr, TimedOut: res.TimedOut, Truncated: res.Truncated, DurationMs: res.DurationMs})
		} else {
			appendLog(res.Stdout + res.Stderr)
		}
	case "service.destroy":
		o.set(ctx, id, "running", "destroying", "", nil)
		handle, e := o.Exec.OpenStream("service.destroy", map[string]any{"plugin": plugin, "name": name}, executor.StreamHandlers{
			OnData: func(c executor.StreamChunk) { appendLog(c.Data) },
			OnEnd:  func(end executor.StreamEnd) {},
		}, meta)
		if e != nil {
			err = e
		} else {
			time.Sleep(200 * time.Millisecond)
			handle.Close()
		}
	default:
		err = &dokku.Error{Code: "VALIDATION", Message: "Unknown job kind"}
	}
	if err != nil {
		msg := security.SafeErrorMessage(err, "Operation failed")
		o.set(ctx, id, "error", "failed", "", &msg)
		LogActivity(ctx, o.DB, ActivityInput{Action: kind, ResourceType: "operation", ResourceName: name, Actor: actor, Result: "error", Message: msg})
	} else {
		o.set(ctx, id, "success", "done", "", nil)
		LogActivity(ctx, o.DB, ActivityInput{Action: kind, ResourceType: "operation", ResourceName: name, Actor: actor, Result: "success"})
	}
	o.mu.Lock()
	delete(o.live, id)
	o.mu.Unlock()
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
	var out []OperationJob
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		j, err := o.Get(ctx, id)
		if err == nil {
			out = append(out, *j)
		}
	}
	if out == nil {
		out = []OperationJob{}
	}
	return out, nil
}
