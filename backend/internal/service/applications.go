package service

import (
	"context"
	"sort"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

type Applications struct {
	repository *repo.Applications
	activity   *repo.Activity
	Exec       *executor.Executor
}

func (a *Applications) metaCtx(ctx context.Context, actor *model.Actor) dokku.RequestMeta {
	email := ""
	if actor != nil {
		email = actor.Email
	}
	return dokku.RequestMeta{Actor: email, ServerID: serverctx.ServerID(ctx), RequestID: security.NewID()}
}

func (a *Applications) List(ctx context.Context, actor *model.Actor) ([]model.Application, error) {
	meta := a.metaCtx(ctx, actor)
	stdout, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "apps.list", map[string]any{}, meta)
	if err != nil {
		return nil, err
	}
	names := dokku.ParseNameList(stdout)
	sort.Strings(names)

	reports := map[string]model.ProcessReport{}
	if out, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "ps.report", map[string]any{}, meta); err == nil {
		for name, block := range dokku.ParseReport(out) {
			reports[name] = processReportFromBlock(block)
		}
	}
	domains := map[string][]string{}
	domainReports := map[string]*model.DomainsReport{}
	if out, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "domains.report", map[string]any{}, meta); err == nil {
		for name, block := range dokku.ParseReport(out) {
			domains[name] = dokku.ParseWords(block["domains app vhosts"])
			globalDomains := dokku.ParseWords(block["domains global vhosts"])
			if globalDomains == nil {
				globalDomains = []string{}
			}
			domainReports[name] = &model.DomainsReport{AppEnabled: dokku.ParseBool(block["domains app enabled"]), GlobalEnabled: dokku.ParseBool(block["domains global enabled"]), GlobalDomains: globalDomains}
		}
	}
	ssl := map[string]bool{}
	if out, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "certs.report", map[string]any{}, meta); err == nil {
		for name, block := range dokku.ParseReport(out) {
			ssl[name] = dokku.ParseBool(block["ssl enabled"]) || block["ssl dir"] != "" && block["ssl dir"] != "-"
		}
	}
	metaMap, _ := a.repository.Metadata(ctx)

	apps := make([]model.Application, 0, len(names))
	for _, name := range names {
		r := reports[name]
		if r.Processes == nil {
			r.Processes = []model.ProcessInfo{}
		}
		status := "unknown"
		if !r.Deployed && reports[name].Processes == nil {
			// zero value means missing report
			if _, ok := reports[name]; !ok {
				status = "unknown"
			}
		}
		if _, ok := reports[name]; ok {
			if !r.Deployed {
				status = "not-deployed"
			} else if r.Running {
				status = "running"
			} else {
				status = "stopped"
			}
		}
		var sslPtr *bool
		if v, ok := ssl[name]; ok {
			sslPtr = &v
		}
		dom := domains[name]
		if dom == nil {
			dom = []string{}
		}
		var report *model.ProcessReport
		if _, ok := reports[name]; ok {
			copy := r
			report = &copy
		}
		var sslInfo *model.SSLInfo
		if sslPtr != nil {
			sslInfo = &model.SSLInfo{Enabled: *sslPtr, Hostnames: dom}
		}
		apps = append(apps, model.Application{
			Name: name, Status: status, Deployed: r.Deployed, Running: r.Running,
			Domains: dom, Processes: r.Processes, SSLEnabled: sslPtr, Metadata: metaMap[name], Report: report, DomainsReport: domainReports[name], SSL: sslInfo,
		})
	}
	return apps, nil
}

func processReportFromBlock(block map[string]string) model.ProcessReport {
	r := model.ProcessReport{
		Deployed:      dokku.ParseBool(block["deployed"]),
		Running:       dokku.ParseBool(block["running"]),
		RestoreOnBoot: dokku.ParseBool(block["restore"]),
		Processes:     []model.ProcessInfo{},
	}
	if v := block["ps restart policy"]; v != "" {
		r.RestartPolicy = &v
	}
	if n := dokku.ParseInteger(block["processes"]); n != nil {
		r.ProcessCount = n
	}
	return r
}

func (a *Applications) Get(ctx context.Context, name string, actor *model.Actor) (*model.Application, error) {
	if err := dokku.ValidateAppName(name); err != nil {
		return nil, &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	meta := a.metaCtx(ctx, actor)
	res, err := dokku.RunOpRaw(ctx, executor.Adapt(a.Exec), "apps.exists", map[string]any{"app": name}, meta)
	if err != nil {
		return nil, err
	}
	if !res.Ok {
		return nil, &dokku.Error{Code: "NOT_FOUND", Message: "App not found"}
	}
	apps, err := a.List(ctx, actor)
	if err != nil {
		return nil, err
	}
	for i := range apps {
		if apps[i].Name == name {
			// enrich with scale
			if out, err := dokku.RunOpCombined(ctx, executor.Adapt(a.Exec), "ps.scale.show", map[string]any{"app": name}, meta); err == nil {
				apps[i].Processes = parseScale(out)
			}
			return &apps[i], nil
		}
	}
	return nil, &dokku.Error{Code: "NOT_FOUND", Message: "App not found"}
}

func parseScale(text string) []model.ProcessInfo {
	scales := dokku.ParseScale(text)
	out := make([]model.ProcessInfo, 0, len(scales))
	for _, s := range scales {
		out = append(out, model.ProcessInfo{Type: s.Type, Quantity: s.Quantity})
	}
	return out
}

func (a *Applications) Restart(ctx context.Context, name string, actor *model.Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.activity, ActivityInput{Action: "app.restart", ResourceType: "app", ResourceName: name, Actor: actor}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "ps.restart", map[string]any{"app": name}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) Start(ctx context.Context, name string, actor *model.Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.activity, ActivityInput{Action: "app.start", ResourceType: "app", ResourceName: name, Actor: actor}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "ps.start", map[string]any{"app": name}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) Stop(ctx context.Context, name string, actor *model.Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.activity, ActivityInput{Action: "app.stop", ResourceType: "app", ResourceName: name, Actor: actor}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "ps.stop", map[string]any{"app": name}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) Rebuild(ctx context.Context, name string, actor *model.Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.activity, ActivityInput{Action: "app.rebuild", ResourceType: "app", ResourceName: name, Actor: actor}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "ps.rebuild", map[string]any{"app": name}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) ListEnv(ctx context.Context, name string, actor *model.Actor) ([]map[string]any, error) {
	if err := dokku.ValidateAppName(name); err != nil {
		return nil, &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	out, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "config.show", map[string]any{"app": name}, a.metaCtx(ctx, actor))
	if err != nil {
		return nil, err
	}
	keys := dokku.ParseConfigKeys(out)
	vars := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		vars = append(vars, map[string]any{"name": k, "masked": true, "maskedValue": "********"})
	}
	return vars, nil
}

func (a *Applications) SetEnv(ctx context.Context, name string, vars map[string]string, actor *model.Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	_, err := WithActivity(ctx, a.activity, ActivityInput{Action: "config.set", ResourceType: "app", ResourceName: name, Actor: actor, Metadata: map[string]any{"keys": keys}}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "config.set", map[string]any{"app": name, "vars": vars}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) UnsetEnv(ctx context.Context, name string, keys []string, actor *model.Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.activity, ActivityInput{Action: "config.unset", ResourceType: "app", ResourceName: name, Actor: actor, Metadata: map[string]any{"keys": keys}}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "config.unset", map[string]any{"app": name, "keys": keys}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) RevealEnv(ctx context.Context, name, key string, actor *model.Actor) (string, error) {
	if err := dokku.ValidateAppName(name); err != nil {
		return "", &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	out, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "config.get", map[string]any{"app": name, "key": key}, a.metaCtx(ctx, actor))
	if err != nil {
		return "", err
	}
	LogActivity(ctx, a.activity, ActivityInput{Action: "config.reveal", ResourceType: "app", ResourceName: name, Actor: actor, Result: "success", Metadata: map[string]any{"key": key}})
	return stringsTrim(out), nil
}

func stringsTrim(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}

func (a *Applications) AddDomains(ctx context.Context, name string, domains []string, actor *model.Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.activity, ActivityInput{Action: "domains.add", ResourceType: "app", ResourceName: name, Actor: actor, Metadata: map[string]any{"domains": domains}}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "domains.add", map[string]any{"app": name, "domains": domains}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) RemoveDomains(ctx context.Context, name string, domains []string, actor *model.Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.activity, ActivityInput{Action: "domains.remove", ResourceType: "app", ResourceName: name, Actor: actor, Metadata: map[string]any{"domains": domains}}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "domains.remove", map[string]any{"app": name, "domains": domains}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) Scale(ctx context.Context, name string, scale map[string]int, actor *model.Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.activity, ActivityInput{Action: "ps.scale", ResourceType: "app", ResourceName: name, Actor: actor, Metadata: map[string]any{"scale": scale}}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "ps.scale.set", map[string]any{"app": name, "scale": scale}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) EnableSSL(ctx context.Context, name string, actor *model.Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.activity, ActivityInput{Action: "tls.enable", ResourceType: "app", ResourceName: name, Actor: actor}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "letsencrypt.enable", map[string]any{"app": name}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) DisableSSL(ctx context.Context, name string, actor *model.Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.activity, ActivityInput{Action: "tls.disable", ResourceType: "app", ResourceName: name, Actor: actor}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "letsencrypt.disable", map[string]any{"app": name}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) UpdateMetadata(ctx context.Context, name string, input model.AppMetadata, actor *model.Actor) (*model.AppMetadata, error) {
	if err := dokku.ValidateAppName(name); err != nil {
		return nil, &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	err := a.repository.UpsertMetadata(ctx, name, input, actorID(actor))
	if err != nil {
		return nil, err
	}
	LogActivity(ctx, a.activity, ActivityInput{Action: "app.metadata.update", ResourceType: "app", ResourceName: name, Actor: actor, Result: "success"})
	if input.Tags == nil {
		input.Tags = []string{}
	}
	return &input, nil
}

func actorID(a *model.Actor) *string {
	if a == nil || a.ID == "" {
		return nil
	}
	return &a.ID
}

func (a *Applications) ListDeployments(ctx context.Context, name string, limit int) ([]map[string]any, error) {
	return a.repository.ListDeployments(ctx, name, limit)
}

func NewApplications(repository *repo.Applications, activity *repo.Activity, exec *executor.Executor) *Applications {
	return &Applications{repository: repository, activity: activity, Exec: exec}
}
