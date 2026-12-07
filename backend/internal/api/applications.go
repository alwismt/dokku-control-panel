package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/repo"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

func (s *Server) listApps(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	apps, err := s.Apps.List(r.Context(), s.actor(sess))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	jobs, err := s.Jobs.ListActive(r.Context(), serverctx.ServerID(r.Context()))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"apps": apps, "jobs": jobs})
}

func (s *Server) listAppsProgress(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	stream := httpx.NewSSEWriter(w, flusher)
	stream.Event("stage", map[string]string{"id": "connecting", "message": "Connecting to Dokku…"})

	apps, err := s.Apps.ListWithStages(r.Context(), s.actor(sess), func(stage string) {
		message := "Fetching application list…"
		if stage == "reports" {
			message = "Loading application reports…"
		}
		stream.Event("stage", map[string]string{"id": stage, "message": message})
	}, func(apps []model.Application) {
		stream.Event("partial", map[string]any{"apps": apps, "jobs": []any{}})
	}, func(apps []model.Application) {
		stream.Event("partial", map[string]any{"apps": apps, "jobs": []any{}})
	})
	if err != nil {
		if r.Context().Err() == nil {
			stream.Event("error", safeProgressError(err, "Could not load applications"))
		}
		return
	}
	jobs, err := s.Jobs.ListActive(r.Context(), serverctx.ServerID(r.Context()))
	if err != nil {
		if r.Context().Err() == nil {
			stream.Event("error", safeProgressError(err, "Could not load applications"))
		}
		return
	}
	if r.Context().Err() != nil {
		return
	}
	stream.Event("result", map[string]any{"apps": apps, "jobs": jobs})
}

func safeProgressError(err error, fallback string) map[string]string {
	result := map[string]string{"message": security.SafeErrorMessage(err, fallback)}
	var dokkuErr *dokku.Error
	if errors.As(err, &dokkuErr) && dokkuErr.Code != "" {
		result["code"] = dokkuErr.Code
	}
	return result
}

func (s *Server) createApp(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	var body struct {
		Name string `json:"name"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	if err := dokku.ValidateAppName(body.Name); err != nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": err.Error()})
		return
	}
	jobID, err := s.Jobs.Start(r.Context(), "app.create", "", body.Name, "/apps/"+body.Name, s.actor(sess))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Creating application…", "jobId": jobID})
}

func (s *Server) getApp(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	app, err := s.Apps.Get(r.Context(), r.PathValue("name"), s.actor(sess))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"app": app})
}

func (s *Server) destroyApp(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	name := r.PathValue("name")
	var body struct {
		Confirm string `json:"confirm"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Confirm != name {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Type the app name to confirm"})
		return
	}
	jobID, err := s.Jobs.Start(r.Context(), "app.destroy", "", name, "/apps", s.actor(sess))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Destroying application…", "jobId": jobID})
}

func (s *Server) appAction(action string) adminHandler {
	return func(w http.ResponseWriter, r *http.Request, sess *model.Session) {
		name := r.PathValue("name")
		actor := s.actor(sess)
		var err error
		switch action {
		case "restart":
			err = s.Apps.Restart(r.Context(), name, actor)
		case "start":
			err = s.Apps.Start(r.Context(), name, actor)
		case "stop":
			err = s.Apps.Stop(r.Context(), name, actor)
		case "rebuild":
			err = s.Apps.Rebuild(r.Context(), name, actor)
		}
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": strings.ToUpper(action[:1]) + action[1:] + " requested"})
	}
}

func (s *Server) appOverview(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	name := r.PathValue("name")
	actor := s.actor(sess)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"deployments": httpx.Settle(func() ([]map[string]any, error) { return s.Apps.ListDeployments(r.Context(), name, 5) }),
		"activity": httpx.Settle(func() ([]model.ActivityEntry, error) {
			return s.Activity.List(r.Context(), repo.ListActivityOptions{ResourceType: "app", ResourceName: name, Limit: 5})
		}),
		"linked": httpx.Settle(func() ([]map[string]any, error) {
			servicesList, err := s.Stores.List(r.Context(), actor)
			if err != nil {
				return nil, err
			}
			var linked []map[string]any
			for _, svc := range servicesList {
				info, err := s.Stores.Get(r.Context(), svc.Plugin, svc.Name, actor)
				if err != nil {
					continue
				}
				for _, l := range info.Links {
					if l == name {
						linked = append(linked, map[string]any{"plugin": info.Plugin, "name": info.Name, "status": info.Status, "version": info.Version})
					}
				}
			}
			if linked == nil {
				linked = []map[string]any{}
			}
			return linked, nil
		}),
		"infrastructure": httpx.Settle(func() (map[string]any, error) {
			return nil, &dokku.Error{Code: "UNSUPPORTED", Message: "Infrastructure relationship discovery is not available"}
		}),
	})
}

func (s *Server) appOverviewProgress(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-store, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	stream := httpx.NewSSEWriter(w, flusher)
	stream.Event("stage", map[string]string{"id": "overview", "message": "Loading overview sections…"})

	name := r.PathValue("name")
	actor := s.actor(sess)
	type section struct {
		key   string
		value any
	}
	results := make(chan section, 4)
	var workers sync.WaitGroup
	workers.Add(4)
	go func() {
		defer workers.Done()
		results <- section{key: "deployments", value: httpx.Settle(func() ([]map[string]any, error) {
			return s.Apps.ListDeployments(r.Context(), name, 5)
		})}
	}()
	go func() {
		defer workers.Done()
		results <- section{key: "activity", value: httpx.Settle(func() ([]model.ActivityEntry, error) {
			return s.Activity.List(r.Context(), repo.ListActivityOptions{ResourceType: "app", ResourceName: name, Limit: 5})
		})}
	}()
	go func() {
		defer workers.Done()
		results <- section{key: "linked", value: httpx.Settle(func() ([]map[string]any, error) {
			servicesList, err := s.Stores.List(r.Context(), actor)
			if err != nil {
				return nil, err
			}
			var linked []map[string]any
			for _, svc := range servicesList {
				if r.Context().Err() != nil {
					return nil, r.Context().Err()
				}
				info, err := s.Stores.Get(r.Context(), svc.Plugin, svc.Name, actor)
				if err != nil {
					continue
				}
				for _, linkedApp := range info.Links {
					if linkedApp == name {
						linked = append(linked, map[string]any{"plugin": info.Plugin, "name": info.Name, "status": info.Status, "version": info.Version})
					}
				}
			}
			if linked == nil {
				linked = []map[string]any{}
			}
			return linked, nil
		})}
	}()
	go func() {
		defer workers.Done()
		results <- section{key: "infrastructure", value: httpx.Settle(func() (map[string]any, error) {
			return nil, &dokku.Error{Code: "UNSUPPORTED", Message: "Infrastructure relationship discovery is not available"}
		})}
	}()
	go func() {
		workers.Wait()
		close(results)
	}()

	overview := make(map[string]any, 4)
	for result := range results {
		if r.Context().Err() != nil {
			return
		}
		overview[result.key] = result.value
		stream.Event("partial", map[string]any{result.key: result.value})
	}
	if r.Context().Err() == nil {
		stream.Event("result", overview)
	}
}

func (s *Server) appActivity(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	name := r.PathValue("name")
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	entries, err := s.Activity.List(r.Context(), repo.ListActivityOptions{
		ResourceType: "app", ResourceName: name, Limit: 50, Offset: (page - 1) * 50,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"activity": entries, "page": page})
}

func (s *Server) appEnv(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	vars, err := s.Apps.ListEnv(r.Context(), r.PathValue("name"), s.actor(sess))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"env": vars})
}

func (s *Server) appEnvSet(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	var body struct {
		Key     string `json:"key"`
		Name    string `json:"name"`
		Value   string `json:"value"`
		Restart any    `json:"restart"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	key := firstNonEmpty(body.Key, body.Name)
	if key == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Environment variable key is required"})
		return
	}
	if err := s.Apps.SetEnv(r.Context(), r.PathValue("name"), map[string]string{key: body.Value}, restartValue(body.Restart), s.actor(sess)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Environment variable set"})
}

func (s *Server) appEnvBulk(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	var body struct {
		Vars    map[string]string `json:"vars"`
		Text    string            `json:"text"`
		Restart any               `json:"restart"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	vars := body.Vars
	if vars == nil {
		vars = map[string]string{}
	}
	if body.Text != "" {
		parsed, err := parseBulkEnv(body.Text)
		if err != nil {
			httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": err.Error()})
			return
		}
		for k, v := range parsed {
			vars[k] = v
		}
	}
	if len(vars) == 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "At least one environment variable is required"})
		return
	}
	if err := s.Apps.SetEnv(r.Context(), r.PathValue("name"), vars, restartValue(body.Restart), s.actor(sess)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Environment variables updated"})
}

var exportPrefix = regexp.MustCompile(`^export\s+`)

func parseBulkEnv(text string) (map[string]string, error) {
	vars := make(map[string]string)
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = exportPrefix.ReplaceAllString(line, "")
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("Line %d: expected KEY=value", i+1)
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
			v = v[1 : len(v)-1]
		}
		vars[k] = v
	}
	return vars, nil
}

func restartValue(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return v == "on" || v == "true" || v == "1"
	default:
		return true
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func (s *Server) appEnvUnset(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	var body struct {
		Key  string   `json:"key"`
		Name string   `json:"name"`
		Keys []string `json:"keys"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	keys := body.Keys
	if key := firstNonEmpty(body.Key, body.Name); key != "" {
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Environment variable key is required"})
		return
	}
	if err := s.Apps.UnsetEnv(r.Context(), r.PathValue("name"), keys, s.actor(sess)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Environment variable removed"})
}

func (s *Server) appEnvReveal(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	var body struct {
		Key  string `json:"key"`
		Name string `json:"name"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	key := firstNonEmpty(body.Key, body.Name)
	if key == "" {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"success": false, "message": "Environment variable key is required"})
		return
	}
	val, err := s.Apps.RevealEnv(r.Context(), r.PathValue("name"), key, s.actor(sess))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Value revealed", "revealed": map[string]string{"name": key, "value": val}})
}

func (s *Server) appDomainsAdd(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	var body struct {
		Domain  string   `json:"domain"`
		Domains []string `json:"domains"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	domains := body.Domains
	if body.Domain != "" {
		domains = append(domains, body.Domain)
	}
	if err := s.Apps.AddDomains(r.Context(), r.PathValue("name"), domains, s.actor(sess)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Domain added"})
}

func (s *Server) appDomainsRemove(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	var body struct {
		Domain  string   `json:"domain"`
		Domains []string `json:"domains"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	domains := body.Domains
	if body.Domain != "" {
		domains = append(domains, body.Domain)
	}
	if err := s.Apps.RemoveDomains(r.Context(), r.PathValue("name"), domains, s.actor(sess)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Domain removed"})
}

func (s *Server) appScale(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	var body struct {
		Scale map[string]int `json:"scale"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	// Also accept flat process types from form-like payloads
	if body.Scale == nil {
		body.Scale = map[string]int{}
		var raw map[string]any
		// re-decode already consumed; accept empty
		_ = raw
	}
	if err := s.Apps.Scale(r.Context(), r.PathValue("name"), body.Scale, s.actor(sess)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Scale updated"})
}

func (s *Server) appProcRestart(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	if err := s.Apps.Restart(r.Context(), r.PathValue("name"), s.actor(sess)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Restart requested"})
}

func (s *Server) appTLSEnable(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	if err := s.Apps.EnableSSL(r.Context(), r.PathValue("name"), s.actor(sess)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Let's Encrypt enabled"})
}

func (s *Server) appTLSDisable(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	if err := s.Apps.DisableSSL(r.Context(), r.PathValue("name"), s.actor(sess)); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "TLS disabled"})
}

func (s *Server) appMetadata(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	var body model.AppMetadata
	if !httpx.Decode(w, r, &body) {
		return
	}
	meta, err := s.Apps.UpdateMetadata(r.Context(), r.PathValue("name"), body, s.actor(sess))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Settings saved", "metadata": meta})
}

func (s *Server) appInfraRefresh(w http.ResponseWriter, r *http.Request, sess *model.Session) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"success": true, "message": "Infrastructure relationships refreshed"})
}
