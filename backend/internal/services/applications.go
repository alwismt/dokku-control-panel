package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"sort"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

type Applications struct {
	DB   *sql.DB
	Exec *executor.Executor
}

type ProcessInfo struct {
	Type     string `json:"type"`
	Quantity int    `json:"quantity"`
}

type ProcessReport struct {
	Deployed      bool          `json:"deployed"`
	Running       bool          `json:"running"`
	RestoreOnBoot bool          `json:"restoreOnBoot"`
	RestartPolicy *string       `json:"restartPolicy"`
	ProcessCount  *int          `json:"processCount"`
	Processes     []ProcessInfo `json:"processes"`
}

type AppMetadata struct {
	DisplayName *string  `json:"displayName"`
	Description *string  `json:"description"`
	Notes       *string  `json:"notes"`
	Tags        []string `json:"tags"`
}

type Application struct {
	Name          string         `json:"name"`
	Status        string         `json:"status"`
	Deployed      bool           `json:"deployed"`
	Running       bool           `json:"running"`
	Domains       []string       `json:"domains"`
	Processes     []ProcessInfo  `json:"processes"`
	SSLEnabled    *bool          `json:"sslEnabled"`
	Metadata      *AppMetadata   `json:"metadata"`
	Report        *ProcessReport `json:"report"`
	DomainsReport *DomainsReport `json:"domainsReport"`
	SSL           *SSLInfo       `json:"ssl"`
}

type DomainsReport struct {
	AppEnabled    bool     `json:"appEnabled"`
	GlobalEnabled bool     `json:"globalEnabled"`
	GlobalDomains []string `json:"globalDomains"`
}
type SSLInfo struct {
	Enabled   bool     `json:"enabled"`
	Hostnames []string `json:"hostnames"`
	ExpiresAt *string  `json:"expiresAt"`
	StartsAt  *string  `json:"startsAt"`
	Issuer    *string  `json:"issuer"`
	Subject   *string  `json:"subject"`
	Verified  *string  `json:"verified"`
}

func (a *Applications) meta(actor *Actor) dokku.RequestMeta {
	email := ""
	if actor != nil {
		email = actor.Email
	}
	return dokku.RequestMeta{Actor: email, ServerID: serverctx.ServerID(context.Background())}
}

func (a *Applications) metaCtx(ctx context.Context, actor *Actor) dokku.RequestMeta {
	email := ""
	if actor != nil {
		email = actor.Email
	}
	return dokku.RequestMeta{Actor: email, ServerID: serverctx.ServerID(ctx), RequestID: security.NewID()}
}

func (a *Applications) List(ctx context.Context, actor *Actor) ([]Application, error) {
	meta := a.metaCtx(ctx, actor)
	stdout, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "apps.list", map[string]any{}, meta)
	if err != nil {
		return nil, err
	}
	names := dokku.ParseNameList(stdout)
	sort.Strings(names)

	reports := map[string]ProcessReport{}
	if out, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "ps.report", map[string]any{}, meta); err == nil {
		for name, block := range dokku.ParseReport(out) {
			reports[name] = processReportFromBlock(block)
		}
	}
	domains := map[string][]string{}
	domainReports := map[string]*DomainsReport{}
	if out, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "domains.report", map[string]any{}, meta); err == nil {
		for name, block := range dokku.ParseReport(out) {
			domains[name] = dokku.ParseWords(block["domains app vhosts"])
			globalDomains := dokku.ParseWords(block["domains global vhosts"])
			if globalDomains == nil {
				globalDomains = []string{}
			}
			domainReports[name] = &DomainsReport{AppEnabled: dokku.ParseBool(block["domains app enabled"]), GlobalEnabled: dokku.ParseBool(block["domains global enabled"]), GlobalDomains: globalDomains}
		}
	}
	ssl := map[string]bool{}
	if out, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "certs.report", map[string]any{}, meta); err == nil {
		for name, block := range dokku.ParseReport(out) {
			ssl[name] = dokku.ParseBool(block["ssl enabled"]) || block["ssl dir"] != "" && block["ssl dir"] != "-"
		}
	}
	metaMap, _ := a.loadMetadata(ctx)

	apps := make([]Application, 0, len(names))
	for _, name := range names {
		r := reports[name]
		if r.Processes == nil {
			r.Processes = []ProcessInfo{}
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
		var report *ProcessReport
		if _, ok := reports[name]; ok {
			copy := r
			report = &copy
		}
		var sslInfo *SSLInfo
		if sslPtr != nil {
			sslInfo = &SSLInfo{Enabled: *sslPtr, Hostnames: dom}
		}
		apps = append(apps, Application{
			Name: name, Status: status, Deployed: r.Deployed, Running: r.Running,
			Domains: dom, Processes: r.Processes, SSLEnabled: sslPtr, Metadata: metaMap[name], Report: report, DomainsReport: domainReports[name], SSL: sslInfo,
		})
	}
	return apps, nil
}

func processReportFromBlock(block map[string]string) ProcessReport {
	r := ProcessReport{
		Deployed:      dokku.ParseBool(block["deployed"]),
		Running:       dokku.ParseBool(block["running"]),
		RestoreOnBoot: dokku.ParseBool(block["restore"]),
		Processes:     []ProcessInfo{},
	}
	if v := block["ps restart policy"]; v != "" {
		r.RestartPolicy = &v
	}
	if n := dokku.ParseInteger(block["processes"]); n != nil {
		r.ProcessCount = n
	}
	return r
}

func (a *Applications) loadMetadata(ctx context.Context) (map[string]*AppMetadata, error) {
	rows, err := a.DB.QueryContext(ctx, `SELECT app_name, display_name, description, notes, tags FROM application_metadata`)
	if err != nil {
		return map[string]*AppMetadata{}, err
	}
	defer rows.Close()
	out := map[string]*AppMetadata{}
	for rows.Next() {
		var name string
		var dn, desc, notes, tags sql.NullString
		if err := rows.Scan(&name, &dn, &desc, &notes, &tags); err != nil {
			return out, err
		}
		m := &AppMetadata{Tags: []string{}}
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

func (a *Applications) Get(ctx context.Context, name string, actor *Actor) (*Application, error) {
	if err := dokku.ValidateAppName(name); err != nil {
		return nil, &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	meta := a.metaCtx(ctx, actor)
	res, err := dokku.RunOpRaw(ctx, AdaptExec(a.Exec), "apps.exists", map[string]any{"app": name}, meta)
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
			if out, err := dokku.RunOpCombined(ctx, AdaptExec(a.Exec), "ps.scale.show", map[string]any{"app": name}, meta); err == nil {
				apps[i].Processes = parseScale(out)
			}
			return &apps[i], nil
		}
	}
	return nil, &dokku.Error{Code: "NOT_FOUND", Message: "App not found"}
}

func parseScale(text string) []ProcessInfo {
	scales := dokku.ParseScale(text)
	out := make([]ProcessInfo, 0, len(scales))
	for _, s := range scales {
		out = append(out, ProcessInfo{Type: s.Type, Quantity: s.Quantity})
	}
	return out
}

func (a *Applications) Restart(ctx context.Context, name string, actor *Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.DB, ActivityInput{Action: "app.restart", ResourceType: "app", ResourceName: name, Actor: actor}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "ps.restart", map[string]any{"app": name}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) Start(ctx context.Context, name string, actor *Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.DB, ActivityInput{Action: "app.start", ResourceType: "app", ResourceName: name, Actor: actor}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "ps.start", map[string]any{"app": name}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) Stop(ctx context.Context, name string, actor *Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.DB, ActivityInput{Action: "app.stop", ResourceType: "app", ResourceName: name, Actor: actor}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "ps.stop", map[string]any{"app": name}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) Rebuild(ctx context.Context, name string, actor *Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.DB, ActivityInput{Action: "app.rebuild", ResourceType: "app", ResourceName: name, Actor: actor}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "ps.rebuild", map[string]any{"app": name}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) ListEnv(ctx context.Context, name string, actor *Actor) ([]map[string]any, error) {
	if err := dokku.ValidateAppName(name); err != nil {
		return nil, &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	out, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "config.show", map[string]any{"app": name}, a.metaCtx(ctx, actor))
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

func (a *Applications) SetEnv(ctx context.Context, name string, vars map[string]string, actor *Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	_, err := WithActivity(ctx, a.DB, ActivityInput{Action: "config.set", ResourceType: "app", ResourceName: name, Actor: actor, Metadata: map[string]any{"keys": keys}}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "config.set", map[string]any{"app": name, "vars": vars}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) UnsetEnv(ctx context.Context, name string, keys []string, actor *Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.DB, ActivityInput{Action: "config.unset", ResourceType: "app", ResourceName: name, Actor: actor, Metadata: map[string]any{"keys": keys}}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "config.unset", map[string]any{"app": name, "keys": keys}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) RevealEnv(ctx context.Context, name, key string, actor *Actor) (string, error) {
	if err := dokku.ValidateAppName(name); err != nil {
		return "", &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	out, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "config.get", map[string]any{"app": name, "key": key}, a.metaCtx(ctx, actor))
	if err != nil {
		return "", err
	}
	LogActivity(ctx, a.DB, ActivityInput{Action: "config.reveal", ResourceType: "app", ResourceName: name, Actor: actor, Result: "success", Metadata: map[string]any{"key": key}})
	return stringsTrim(out), nil
}

func stringsTrim(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}

func (a *Applications) AddDomains(ctx context.Context, name string, domains []string, actor *Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.DB, ActivityInput{Action: "domains.add", ResourceType: "app", ResourceName: name, Actor: actor, Metadata: map[string]any{"domains": domains}}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "domains.add", map[string]any{"app": name, "domains": domains}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) RemoveDomains(ctx context.Context, name string, domains []string, actor *Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.DB, ActivityInput{Action: "domains.remove", ResourceType: "app", ResourceName: name, Actor: actor, Metadata: map[string]any{"domains": domains}}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "domains.remove", map[string]any{"app": name, "domains": domains}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) Scale(ctx context.Context, name string, scale map[string]int, actor *Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.DB, ActivityInput{Action: "ps.scale", ResourceType: "app", ResourceName: name, Actor: actor, Metadata: map[string]any{"scale": scale}}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "ps.scale.set", map[string]any{"app": name, "scale": scale}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) EnableSSL(ctx context.Context, name string, actor *Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.DB, ActivityInput{Action: "tls.enable", ResourceType: "app", ResourceName: name, Actor: actor}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "letsencrypt.enable", map[string]any{"app": name}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) DisableSSL(ctx context.Context, name string, actor *Actor) error {
	if err := dokku.ValidateAppName(name); err != nil {
		return &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	_, err := WithActivity(ctx, a.DB, ActivityInput{Action: "tls.disable", ResourceType: "app", ResourceName: name, Actor: actor}, func() (struct{}, error) {
		_, err := dokku.RunOp(ctx, AdaptExec(a.Exec), "letsencrypt.disable", map[string]any{"app": name}, a.metaCtx(ctx, actor))
		return struct{}{}, err
	})
	return err
}

func (a *Applications) UpdateMetadata(ctx context.Context, name string, input AppMetadata, actor *Actor) (*AppMetadata, error) {
	if err := dokku.ValidateAppName(name); err != nil {
		return nil, &dokku.Error{Code: "VALIDATION", Message: err.Error()}
	}
	tagsJSON, _ := json.Marshal(input.Tags)
	now := time.Now().UnixMilli()
	_, err := a.DB.ExecContext(ctx, `INSERT INTO application_metadata (app_name, display_name, description, notes, tags, created_by, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT(app_name) DO UPDATE SET display_name=excluded.display_name, description=excluded.description, notes=excluded.notes, tags=excluded.tags, updated_at=excluded.updated_at`,
		name, input.DisplayName, input.Description, input.Notes, string(tagsJSON), actorID(actor), now, now)
	if err != nil {
		return nil, err
	}
	LogActivity(ctx, a.DB, ActivityInput{Action: "app.metadata.update", ResourceType: "app", ResourceName: name, Actor: actor, Result: "success"})
	if input.Tags == nil {
		input.Tags = []string{}
	}
	return &input, nil
}

func actorID(a *Actor) *string {
	if a == nil || a.ID == "" {
		return nil
	}
	return &a.ID
}

func (a *Applications) ListDeployments(ctx context.Context, name string, limit int) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 5
	}
	rows, err := a.DB.QueryContext(ctx, `SELECT id, app_name, status, source, commit_sha, commit_message, triggered_by, started_at, finished_at FROM deployment_history WHERE app_name=? ORDER BY started_at DESC LIMIT ?`, name, limit)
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
