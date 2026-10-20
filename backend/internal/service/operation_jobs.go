package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

type OperationJobs struct {
	repository *repo.Jobs
	activity   *repo.Activity
	Exec       *executor.Executor
	mu         sync.Mutex
	live       map[string]bool
	ctx        context.Context
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	stopping   bool
}

func NewOperationJobs(parent context.Context, repository *repo.Jobs, activity *repo.Activity, exec *executor.Executor) *OperationJobs {
	ctx, cancel := context.WithCancel(parent)
	return &OperationJobs{repository: repository, activity: activity, Exec: exec, live: map[string]bool{}, ctx: ctx, cancel: cancel}
}

func (o *OperationJobs) Start(ctx context.Context, kind, plugin, resourceName, redirectTo string, actor *model.Actor) (string, error) {
	if kind == "plugin.install" && (plugin != "letsencrypt" || resourceName != "letsencrypt") {
		return "", &dokku.Error{Code: "VALIDATION", Message: "Unsupported plugin setup"}
	}
	id := security.NewID()
	now := time.Now().UnixMilli()
	serverID := serverctx.ServerID(ctx)
	var pluginPtr *string
	if plugin != "" {
		pluginPtr = &plugin
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.stopping || o.ctx.Err() != nil {
		return "", fmt.Errorf("operation jobs are shutting down")
	}
	if kind == "plugin.install" {
		ids, err := o.repository.ActivePluginSetups(ctx, serverID, plugin)
		if err != nil {
			return "", err
		}
		for _, activeID := range ids {
			job, err := o.repository.Get(ctx, activeID)
			if err != nil {
				return "", err
			}
			if o.live[activeID] && job.Kind == kind && job.Plugin != nil && *job.Plugin == plugin {
				return activeID, nil
			}
		}
	}
	err := o.repository.Insert(ctx, model.OperationJob{ID: id, ServerID: serverID, Kind: kind, Plugin: pluginPtr, ResourceName: resourceName, RedirectTo: redirectTo, CreatedBy: actorID(actor)}, now)
	if err != nil {
		return "", err
	}
	o.live[id] = true
	o.wg.Add(1)
	go func() { defer o.wg.Done(); o.run(id, serverID, kind, plugin, resourceName, actor) }()
	return id, nil
}

func (o *OperationJobs) run(id, serverID, kind, plugin, name string, actor *model.Actor) {
	defer func() { o.mu.Lock(); delete(o.live, id); o.mu.Unlock() }()
	ctx := serverctx.WithServerID(o.ctx, serverID)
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
		err := o.repository.AppendLog(ctx, id, line)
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
		var end executor.StreamEnd
		select {
		case end = <-done:
		case <-ctx.Done():
			handle.Close()
			progress.Flush()
			return ctx.Err()
		}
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
	case "plugin.install":
		err = o.setupLetsEncrypt(ctx, id, meta, appendLog, stream)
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
		LogActivity(ctx, o.activity, ActivityInput{Action: kind, ResourceType: "operation", ResourceName: name, Actor: actor, Result: "error", Message: msg})
	} else {
		o.set(ctx, id, "success", "done", "", nil)
		LogActivity(ctx, o.activity, ActivityInput{Action: kind, ResourceType: "operation", ResourceName: name, Actor: actor, Result: "success"})
	}
}

func (o *OperationJobs) set(ctx context.Context, id, status, phase, _ string, errMsg *string) {
	_ = o.repository.Set(ctx, id, status, phase, errMsg)
}

func (o *OperationJobs) ListActive(ctx context.Context, serverID string) ([]model.OperationJob, error) {
	ids, err := o.repository.ActiveIDs(ctx, serverID)
	if err != nil {
		return nil, err
	}
	out := []model.OperationJob{}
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

// Shutdown lets existing operations finish until the deadline, then cancels their
// transports. Workers always exit before the caller can close the database.
func (o *OperationJobs) Shutdown(ctx context.Context) {
	o.Stop()
	done := make(chan struct{})
	go func() { o.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		o.cancel()
		<-done
	}
	o.cancel()
}

func (o *OperationJobs) Get(ctx context.Context, id string) (*model.OperationJob, error) {
	j, err := o.repository.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	o.mu.Lock()
	j.Live = o.live[id]
	o.mu.Unlock()
	if !j.Live && (j.Status == "queued" || j.Status == "running") {
		msg := "Server process restarted during the operation. Check Dokku before retrying."
		if err := o.repository.Recover(ctx, id, msg); err != nil {
			return nil, err
		}
		return o.Get(ctx, id)
	}
	switch j.Kind {
	case "plugin.install":
		j.SuccessMessage = "Let's Encrypt installed and automatic renewal configured"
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
	return j, nil
}

// Stop rejects new submissions while allowing already accepted jobs to finish.
func (o *OperationJobs) Stop() { o.mu.Lock(); o.stopping = true; o.mu.Unlock() }
