package service

import (
	"context"
	"sort"
	"strings"
	"sync"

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
	return a.ListWithProgress(ctx, actor, nil)
}

// ListWithProgress reports safe, coarse-grained stages without exposing Dokku output.
func (a *Applications) ListWithProgress(ctx context.Context, actor *model.Actor, progress func(string)) ([]model.Application, error) {
	return a.ListWithStages(ctx, actor, progress, nil, nil)
}

// ListWithStages reports app names as soon as apps:list returns, before optional reports finish.
func (a *Applications) ListWithStages(ctx context.Context, actor *model.Actor, progress func(string), namesReady func([]model.Application), reportsReady func([]model.Application)) ([]model.Application, error) {
	meta := a.metaCtx(ctx, actor)
	if progress != nil {
		progress("app-list")
	}
	stdout, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "apps.list", map[string]any{}, meta)
	if err != nil {
		return nil, err
	}
	names := dokku.ParseNameList(stdout)
	sort.Strings(names)

	apps := make([]model.Application, 0, len(names))
	for _, name := range names {
		apps = append(apps, model.Application{Name: name, Status: "unknown", Domains: []string{}, Processes: []model.ProcessInfo{}})
	}
	if namesReady != nil {
		namesReady(apps)
	}
	if len(names) == 0 {
		return apps, nil
	}
	if progress != nil {
		progress("reports")
	}
	reports := loadApplicationReportsWithProgress(ctx, executor.Adapt(a.Exec), "", meta, func(reports applicationReports) {
		if reportsReady != nil {
			reportsReady(applicationsFromReports(names, reports, nil))
		}
	})
	metaMap, _ := a.repository.Metadata(ctx)
	apps = applicationsFromReports(names, reports, metaMap)
	return apps, nil
}

func applicationsFromReports(names []string, reports applicationReports, metadata map[string]*model.AppMetadata) []model.Application {
	apps := make([]model.Application, 0, len(names))
	for _, name := range names {
		var meta *model.AppMetadata
		if metadata != nil {
			meta = metadata[name]
		}
		apps = append(apps, reports.application(name, meta))
	}
	return apps
}

// Reports are optional: a failed command must not cancel successful siblings.
// The SSH manager enforces its shared session limit across concurrent requests.
type applicationReports struct {
	process, domains, certs map[string]map[string]string
	scale                   *string
}

func loadApplicationReports(ctx context.Context, exec dokku.ExecFunc, name string, meta dokku.RequestMeta) applicationReports {
	return loadApplicationReportsWithProgress(ctx, exec, name, meta, nil)
}

func loadApplicationReportsWithProgress(ctx context.Context, exec dokku.ExecFunc, name string, meta dokku.RequestMeta, progress func(applicationReports)) applicationReports {
	args := map[string]any{}
	if name != "" {
		args["app"] = name
	}
	type reportResult struct {
		key, value string
		err        error
	}
	results := make(chan reportResult, 4)
	var wg sync.WaitGroup
	for _, report := range []struct{ op, key string }{{"ps.report", "process"}, {"domains.report", "domains"}, {"certs.report", "certs"}} {
		report := report
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ctx.Err() != nil {
				return
			}
			out, err := dokku.RunOp(ctx, exec, report.op, args, meta)
			results <- reportResult{key: report.key, value: out, err: err}
		}()
	}
	if name != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ctx.Err() != nil {
				return
			}
			out, err := dokku.RunOpCombined(ctx, exec, "ps.scale.show", args, meta)
			results <- reportResult{key: "scale", value: out, err: err}
		}()
	}
	go func() { wg.Wait(); close(results) }()
	reports := applicationReports{process: map[string]map[string]string{}, domains: map[string]map[string]string{}, certs: map[string]map[string]string{}}
	for result := range results {
		if result.err == nil {
			switch result.key {
			case "process":
				reports.process = dokku.ParseReport(result.value)
			case "domains":
				reports.domains = dokku.ParseReport(result.value)
			case "certs":
				reports.certs = dokku.ParseReport(result.value)
			case "scale":
				reports.scale = &result.value
			}
		}
		if progress != nil {
			progress(reports)
		}
	}
	return reports
}

func (reports applicationReports) application(name string, metadata *model.AppMetadata) model.Application {
	app := model.Application{Name: name, Status: "unknown", Domains: []string{}, Processes: []model.ProcessInfo{}, Metadata: metadata}
	if block, ok := reports.process[name]; ok {
		r := processReportFromBlock(block)
		app.Report = &r
		app.Deployed, app.Running, app.Processes = r.Deployed, r.Running, r.Processes
		switch {
		case !r.Deployed:
			app.Status = "not-deployed"
		case r.Running:
			app.Status = "running"
		default:
			app.Status = "stopped"
		}
	}
	if block, ok := reports.domains[name]; ok {
		if domains := dokku.ParseWords(block["domains app vhosts"]); domains != nil {
			app.Domains = domains
		}
		globalDomains := dokku.ParseWords(block["domains global vhosts"])
		if globalDomains == nil {
			globalDomains = []string{}
		}
		app.DomainsReport = &model.DomainsReport{AppEnabled: dokku.ParseBool(block["domains app enabled"]), GlobalEnabled: dokku.ParseBool(block["domains global enabled"]), GlobalDomains: globalDomains}
	}
	if block, ok := reports.certs[name]; ok {
		if value := strings.ToLower(strings.TrimSpace(block["ssl enabled"])); value == "true" || value == "false" {
			enabled := value == "true"
			app.SSLEnabled = &enabled
			app.SSL = certificateFromReport(block, enabled)
		}
	}
	if reports.scale != nil {
		app.Processes = parseScale(*reports.scale)
	}
	return app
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
	reports := loadApplicationReports(ctx, executor.Adapt(a.Exec), name, meta)
	metadata, _ := a.repository.MetadataForApp(ctx, name)
	app := reports.application(name, metadata)
	return &app, nil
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

func (a *Applications) SetEnv(ctx context.Context, name string, vars map[string]string, restart bool, actor *model.Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	_, err := WithActivity(ctx, a.activity, ActivityInput{Action: "config.set", ResourceType: "app", ResourceName: name, Actor: actor, Metadata: map[string]any{"keys": keys}}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "config.set", map[string]any{"app": name, "vars": vars, "restart": restart}, a.metaCtx(ctx, actor))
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
	app, err := a.Get(ctx, name, actor)
	if err != nil {
		return err
	}
	if app.SSLEnabled == nil || !app.Deployed || len(app.Domains) == 0 {
		return &dokku.Error{Code: "VALIDATION", Message: "Deploy this app, add a domain, and confirm its TLS status before requesting a certificate"}
	}
	_, err = WithActivity(ctx, a.activity, ActivityInput{Action: "tls.enable", ResourceType: "app", ResourceName: name, Actor: actor}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, executor.Adapt(a.Exec), "letsencrypt.enable", map[string]any{"app": name}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) DisableSSL(ctx context.Context, name string, actor *model.Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	app, err := a.Get(ctx, name, actor)
	if err != nil {
		return err
	}
	if app.SSLEnabled == nil {
		return &dokku.Error{Code: "VALIDATION", Message: "Confirm this app's TLS status before changing certificates"}
	}
	_, err = WithActivity(ctx, a.activity, ActivityInput{Action: "tls.disable", ResourceType: "app", ResourceName: name, Actor: actor}, func() (struct{}, error) {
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
