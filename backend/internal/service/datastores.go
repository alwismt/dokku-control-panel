package service

import (
	"context"
	"sort"
	"strings"
	"sync"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
	"github.com/alwismt/dokku-control-panel/backend/internal/validation"
)

type Datastores struct {
	Exec *executor.Executor
}

func (d *Datastores) meta(ctx context.Context, actor *model.Actor) dokku.RequestMeta {
	email := ""
	if actor != nil {
		email = actor.Email
	}
	return dokku.RequestMeta{Actor: email, ServerID: serverctx.ServerID(ctx), RequestID: security.NewID()}
}

var servicePlugins = []string{"postgres", "redis", "mysql", "mariadb"}

func (d *Datastores) List(ctx context.Context, actor *model.Actor) ([]model.ServiceInfo, error) {
	return d.ListWithProgress(ctx, actor, nil)
}

// ListWithProgress loads plugin lists concurrently and reports each completed group.
func (d *Datastores) ListWithProgress(ctx context.Context, actor *model.Actor, progress func([]model.ServiceInfo)) ([]model.ServiceInfo, error) {
	meta := d.meta(ctx, actor)
	type result struct {
		plugin   string
		services []model.ServiceInfo
		err      error
	}
	results := make(chan result, len(servicePlugins))
	var wg sync.WaitGroup
	for _, plugin := range servicePlugins {
		plugin := plugin
		wg.Add(1)
		go func() {
			defer wg.Done()
			stdout, err := dokku.RunOp(ctx, executor.Adapt(d.Exec), "service.list", map[string]any{"plugin": plugin}, meta)
			group := []model.ServiceInfo{}
			if err == nil {
				for _, name := range dokku.ParseNameList(stdout) {
					group = append(group, model.ServiceInfo{Plugin: plugin, Name: name, Links: []string{}})
				}
			}
			results <- result{plugin: plugin, services: group, err: err}
		}()
	}
	go func() { wg.Wait(); close(results) }()
	out := []model.ServiceInfo{}
	var firstErr error
	for result := range results {
		if result.err != nil {
			if de, ok := result.err.(*dokku.Error); !ok || de.Code != "PLUGIN_MISSING" {
				if firstErr == nil {
					firstErr = result.err
				}
			}
			continue
		}
		out = append(out, result.services...)
		if progress != nil {
			partial := append([]model.ServiceInfo(nil), out...)
			sortServiceInfo(partial)
			progress(partial)
		}
	}
	if firstErr != nil {
		return nil, firstErr
	}
	sortServiceInfo(out)
	return out, nil
}

func sortServiceInfo(out []model.ServiceInfo) {
	sort.Slice(out, func(i, j int) bool {
		if out[i].Plugin == out[j].Plugin {
			return out[i].Name < out[j].Name
		}
		return out[i].Plugin < out[j].Plugin
	})
}

func (d *Datastores) Get(ctx context.Context, plugin, name string, actor *model.Actor) (*model.ServiceInfo, error) {
	if err := dokku.ValidatePlugin(plugin); err != nil {
		return nil, &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	meta := d.meta(ctx, actor)
	stdout, err := dokku.RunOp(ctx, executor.Adapt(d.Exec), "service.info", map[string]any{"plugin": plugin, "name": name}, meta)
	if err != nil {
		return nil, err
	}
	return parseServiceInfo(plugin, name, stdout), nil
}

// Only known operational fields may reach the overview. Reports also contain DSNs,
// custom environment values and config options, so returning the whole report is unsafe.
var serviceDetailKeys = []string{
	"status", "version", "image", "image version", "internal ip", "exposed ports",
	"config dir", "data dir", "service root", "id", "backend", "definition",
	"memory", "shm size", "restart policy", "log driver", "initial network",
	"post create network", "post start network",
}

func parseServiceInfo(plugin, name, stdout string) *model.ServiceInfo {
	kv := map[string]string{}
	for key, value := range dokku.ParseKeyValues(stdout) {
		kv[dokku.NormalizeKey(strings.ReplaceAll(key, "-", " "))] = value
	}
	details := map[string]string{}
	for _, key := range serviceDetailKeys {
		if value, present := kv[key]; present {
			details[key] = security.RedactSecretsInText(value)
		}
	}
	info := &model.ServiceInfo{Plugin: plugin, Name: name, Links: dokku.ParseWords(kv["links"]), Details: details}
	if v := details["status"]; v != "" {
		info.Status = &v
	}
	if v := details["version"]; v != "" {
		info.Version = &v
	}
	if info.Links == nil {
		info.Links = []string{}
	}
	return info
}

func (d *Datastores) Link(ctx context.Context, plugin, name, app string, actor *model.Actor) error {
	_, err := dokku.RunOp(ctx, executor.Adapt(d.Exec), "service.link", map[string]any{"plugin": plugin, "name": name, "app": app}, d.meta(ctx, actor))
	return err
}

func (d *Datastores) Unlink(ctx context.Context, plugin, name, app string, actor *model.Actor) error {
	_, err := dokku.RunOp(ctx, executor.Adapt(d.Exec), "service.unlink", map[string]any{"plugin": plugin, "name": name, "app": app}, d.meta(ctx, actor))
	return err
}

func (d *Datastores) Start(ctx context.Context, plugin, name string, actor *model.Actor) error {
	_, err := dokku.RunOp(ctx, executor.Adapt(d.Exec), "service.start", map[string]any{"plugin": plugin, "name": name}, d.meta(ctx, actor))
	return err
}

func (d *Datastores) Stop(ctx context.Context, plugin, name string, actor *model.Actor) error {
	_, err := dokku.RunOp(ctx, executor.Adapt(d.Exec), "service.stop", map[string]any{"plugin": plugin, "name": name}, d.meta(ctx, actor))
	return err
}

func (d *Datastores) Restart(ctx context.Context, plugin, name string, actor *model.Actor) error {
	_, err := dokku.RunOp(ctx, executor.Adapt(d.Exec), "service.restart", map[string]any{"plugin": plugin, "name": name}, d.meta(ctx, actor))
	return err
}

// ValidateServiceLogs validates input before either snapshot or streaming execution.
func ValidateServiceLogs(plugin, name string, lines int) error {
	if err := validation.Plugin(plugin); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	if err := validation.ServiceName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	if lines < 1 || lines > 1000 {
		return &dokku.Error{Code: "VALIDATION", Message: "lines must be an integer from 1 to 1000"}
	}
	return nil
}

func datastoreLogContainer(ctx context.Context, exec dokku.ExecFunc, plugin, name string, meta dokku.RequestMeta) (string, error) {
	out, err := dokku.RunOp(ctx, exec, "service.info", map[string]any{"plugin": plugin, "name": name}, meta)
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(dokku.ParseKeyValues(out)["id"])
	if id == "" || id == "-" {
		return "", &dokku.Error{Code: "NOT_FOUND", Message: "The service has no container available for logs."}
	}
	if err := validation.ContainerRef(id); err != nil {
		return "", &dokku.Error{Code: "FAILED", Message: "Dokku reported an invalid service container ID."}
	}
	return id, nil
}

func (d *Datastores) Logs(ctx context.Context, plugin, name string, lines int, actor *model.Actor) (string, error) {
	if lines <= 0 {
		lines = 100
	}
	if err := ValidateServiceLogs(plugin, name, lines); err != nil {
		return "", err
	}
	exec, meta := executor.Adapt(d.Exec), d.meta(ctx, actor)
	container, err := datastoreLogContainer(ctx, exec, plugin, name, meta)
	if err != nil {
		return "", err
	}
	return dokku.RunOpCombined(ctx, exec, "docker.logs.tail", map[string]any{"container": container, "lines": lines}, meta)
}

// OpenLogs resolves the actual container on the selected server before following it.
// Using Docker avoids incompatible log flags across datastore plugin generations.
func (d *Datastores) OpenLogs(ctx context.Context, plugin, name string, lines int, actor *model.Actor, handlers executor.StreamHandlers) (executor.StreamHandle, error) {
	if err := ValidateServiceLogs(plugin, name, lines); err != nil {
		return nil, err
	}
	meta := d.meta(ctx, actor)
	container, err := datastoreLogContainer(ctx, executor.Adapt(d.Exec), plugin, name, meta)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return d.Exec.OpenStream("docker.logs.follow", map[string]any{"container": container, "lines": lines}, handlers, executor.RequestMeta{ServerID: meta.ServerID, Actor: meta.Actor, RequestID: meta.RequestID})
}

func NewDatastores(exec *executor.Executor) *Datastores { return &Datastores{Exec: exec} }
