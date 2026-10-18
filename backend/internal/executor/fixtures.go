package executor

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type FixtureExecutor struct {
	mu       sync.Mutex
	apps     map[string]fixtureApp
	services map[string]map[string]fixtureService
}

type fixtureApp struct {
	deployed, running bool
	scale             map[string]int
	domains           []string
	config            map[string]string
}

type fixtureService struct {
	status  string
	version string
	links   []string
}

func NewFixtureExecutor() *FixtureExecutor { f := &FixtureExecutor{}; f.Reset(); return f }

func (f *FixtureExecutor) Reset() {
	f.apps = map[string]fixtureApp{
		"web-frontend": {true, true, map[string]int{"web": 2}, []string{"app.example.com", "www.example.com"}, map[string]string{"NODE_ENV": "production", "PORT": "5000", "DATABASE_URL": "postgres://u:fixture-pass@db:5432/web"}},
		"api-service":  {true, true, map[string]int{"web": 1, "worker": 2}, []string{"api.example.com"}, map[string]string{"API_TOKEN": "fixture-token", "LOG_LEVEL": "info"}},
		"fresh-app":    {false, false, map[string]int{}, nil, map[string]string{}},
	}
	f.services = map[string]map[string]fixtureService{
		"postgres": {"main-db": {status: "running", version: "16", links: []string{"web-frontend"}}},
		"redis":    {"cache": {status: "running", version: "7", links: []string{"api-service"}}},
	}
}

func (f *FixtureExecutor) Run(op string, args map[string]any) ExecResult {
	f.mu.Lock()
	defer f.mu.Unlock()
	ok := func(out string) ExecResult {
		return ExecResult{Ok: true, ExitCode: intPtr(0), Stdout: out, DurationMs: 1}
	}
	fail := func(code int, msg string) ExecResult {
		return ExecResult{Ok: false, ExitCode: intPtr(code), Stderr: msg, DurationMs: 1}
	}
	appName, _ := args["app"].(string)

	switch op {
	case "version":
		return ok("dokku version 0.38.31\n")
	case "plugin.list":
		return ok("  letsencrypt  0.9.4 enabled   Automated installation of let's encrypt certificates\n  postgres     1.40.0 enabled   Official postgres plugin\n  redis        1.38.0 enabled   Official redis plugin\n")
	case "apps.list":
		names := make([]string, 0, len(f.apps))
		for n := range f.apps {
			names = append(names, n)
		}
		sort.Strings(names)
		return ok("=====> My Apps\n" + strings.Join(names, "\n") + "\n")
	case "apps.exists":
		if _, exists := f.apps[appName]; exists {
			return ok("")
		}
		return fail(1, " !     App "+appName+" does not exist")
	case "ps.report":
		var b strings.Builder
		names := sortedKeys(f.apps)
		if appName != "" {
			names = []string{appName}
		}
		for _, n := range names {
			app, exists := f.apps[n]
			if !exists {
				continue
			}
			b.WriteString(fmt.Sprintf("=====> %s ps information\n", n))
			b.WriteString(fmt.Sprintf("       Deployed:                      %v\n", app.deployed))
			b.WriteString(fmt.Sprintf("       Running:                       %v\n", app.running))
			b.WriteString("       Restore:                       true\n")
			b.WriteString("       Processes:                     1\n")
		}
		return ok(b.String())
	case "ps.scale.show":
		app, exists := f.apps[appName]
		if !exists {
			return fail(1, " !     App does not exist")
		}
		var b strings.Builder
		b.WriteString(fmt.Sprintf("-----> Scaling for %s\n", appName))
		b.WriteString("proctype            qty\n")
		for t, q := range app.scale {
			b.WriteString(fmt.Sprintf("%-20s%d\n", t, q))
		}
		return ok(b.String())
	case "ps.scale.set", "ps.restart", "ps.start", "ps.stop", "ps.rebuild":
		app, exists := f.apps[appName]
		if !exists {
			return fail(1, " !     App does not exist")
		}
		if op == "ps.start" {
			app.running = true
			app.deployed = true
		}
		if op == "ps.stop" {
			app.running = false
		}
		if scale, ok := args["scale"].(map[string]int); ok {
			app.scale = scale
		}
		f.apps[appName] = app
		return ok("")
	case "domains.report":
		var b strings.Builder
		names := sortedKeys(f.apps)
		if appName != "" {
			names = []string{appName}
		}
		for _, n := range names {
			app := f.apps[n]
			b.WriteString(fmt.Sprintf("=====> %s domains information\n", n))
			b.WriteString("       Domains app enabled:           true\n")
			b.WriteString("       Domains app vhosts:            " + strings.Join(app.domains, " ") + "\n")
			b.WriteString("       Domains global enabled:        true\n")
			b.WriteString("       Domains global vhosts:         example.com\n")
		}
		return ok(b.String())
	case "domains.add":
		app := f.apps[appName]
		if ds, ok := args["domains"].([]string); ok {
			app.domains = append(app.domains, ds...)
		}
		f.apps[appName] = app
		return ok("")
	case "domains.remove":
		app := f.apps[appName]
		remove := map[string]bool{}
		if ds, ok := args["domains"].([]string); ok {
			for _, d := range ds {
				remove[d] = true
			}
		}
		var keep []string
		for _, d := range app.domains {
			if !remove[d] {
				keep = append(keep, d)
			}
		}
		app.domains = keep
		f.apps[appName] = app
		return ok("")
	case "certs.report":
		var b strings.Builder
		for _, n := range sortedKeys(f.apps) {
			b.WriteString(fmt.Sprintf("=====> %s ssl information\n", n))
			b.WriteString("       Ssl enabled:                   true\n")
			b.WriteString("       Ssl dir:                       /var/lib/dokku/certs\n")
		}
		return ok(b.String())
	case "letsencrypt.enable", "letsencrypt.disable":
		return ok("")
	case "config.show":
		app, found := f.apps[appName]
		if !found {
			return fail(1, " !     App does not exist")
		}
		var b strings.Builder
		b.WriteString("=====> " + appName + " env vars\n")
		keys := sortedKeys(app.config)
		for _, k := range keys {
			b.WriteString(fmt.Sprintf("%-24s %s\n", k+":", app.config[k]))
		}
		return ok(b.String())
	case "config.get":
		app, found := f.apps[appName]
		if !found {
			return fail(1, " !     App does not exist")
		}
		key, _ := args["key"].(string)
		return ok(app.config[key] + "\n")
	case "config.set":
		app, found := f.apps[appName]
		if !found {
			return fail(1, " !     App does not exist")
		}
		if app.config == nil {
			app.config = map[string]string{}
		}
		if vars, ok := args["vars"].(map[string]string); ok {
			for k, v := range vars {
				app.config[k] = v
			}
		}
		f.apps[appName] = app
		return ok("")
	case "config.unset":
		app, found := f.apps[appName]
		if !found {
			return fail(1, " !     App does not exist")
		}
		if keys, ok := args["keys"].([]string); ok {
			for _, k := range keys {
				delete(app.config, k)
			}
		}
		f.apps[appName] = app
		return ok("")
	case "logs.tail":
		n, _ := args["lines"].(int)
		if n <= 0 {
			n = 100
		}
		var lines []string
		for i := 0; i < n && i < 50; i++ {
			lines = append(lines, fixtureLogLine(appName, i-n))
		}
		return ok(strings.Join(lines, "\n") + "\n")
	case "service.list":
		plugin, _ := args["plugin"].(string)
		svcs := f.services[plugin]
		names := sortedKeys(svcs)
		return ok("=====> " + plugin + " services\n" + strings.Join(names, "\n") + "\n")
	case "service.info":
		plugin, _ := args["plugin"].(string)
		name, _ := args["name"].(string)
		svc, ok2 := f.services[plugin][name]
		if !ok2 {
			return fail(1, " !     service does not exist")
		}
		return ok(fmt.Sprintf("=====> %s %s information\n       Status: %s\n       Version: %s\n       Links: %s\n", plugin, name, svc.status, svc.version, strings.Join(svc.links, " ")))
	case "service.create":
		plugin, _ := args["plugin"].(string)
		name, _ := args["name"].(string)
		if f.services[plugin] == nil {
			f.services[plugin] = map[string]fixtureService{}
		}
		f.services[plugin][name] = fixtureService{status: "running", version: "1", links: []string{}}
		return ok("-----> Created " + plugin + " service " + name + "\n")
	case "service.link", "service.unlink", "service.start", "service.stop", "service.restart":
		return ok("")
	case "service.logs":
		return ok("fixture service log line 1\nfixture service log line 2\n")
	case "docker.ps":
		return ok(`{"ID":"abc123def456","Names":"/web-frontend.web.1","Image":"dokku/web-frontend:latest","State":"running","Status":"Up 2 hours","Labels":"com.dokku.app-name=web-frontend"}` + "\n")
	case "docker.version":
		return ok(`{"Version":"27.0.0"}` + "\n")
	default:
		return ok("")
	}
}

func (f *FixtureExecutor) Stream(op string, args map[string]any, h StreamHandlers) StreamHandle {
	closed := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { h.OnEnd(StreamEnd{ExitCode: intPtr(0), Reason: "exit"}) }()
		switch op {
		case "apps.create":
			f.mu.Lock()
			f.apps[args["app"].(string)] = fixtureApp{config: map[string]string{}, scale: map[string]int{}}
			f.mu.Unlock()
			h.OnData(StreamChunk{Stream: "stderr", Data: "-----> Creating " + args["app"].(string) + "...\n"})
			return
		case "apps.destroy":
			f.mu.Lock()
			delete(f.apps, args["app"].(string))
			f.mu.Unlock()
			h.OnData(StreamChunk{Stream: "stderr", Data: "-----> Destroying " + args["app"].(string) + "...\n"})
			return
		case "service.destroy":
			f.mu.Lock()
			plugin, _ := args["plugin"].(string)
			name, _ := args["name"].(string)
			delete(f.services[plugin], name)
			f.mu.Unlock()
			h.OnData(StreamChunk{Stream: "stderr", Data: "-----> Destroying service...\n"})
			return
		}
		app, _ := args["app"].(string)
		for i := 0; i < 10; i++ {
			select {
			case <-closed:
				return
			default:
				h.OnData(StreamChunk{Stream: "stdout", Data: fixtureLogLine(app, i-10) + "\n"})
				time.Sleep(10 * time.Millisecond)
			}
		}
	}()
	return closeHandle(sync.OnceFunc(func() { close(closed); <-done }))
}

type closeHandle func()

func (c closeHandle) Close() { c() }

func fixtureLogLine(app string, off int) string {
	return fmt.Sprintf("%s %s[web.1]: GET /health 200 %dms", time.Now().Add(time.Duration(off)*time.Second).UTC().Format(time.RFC3339), app, 5+((-off)%40))
}

func sortedKeys[T any](m map[string]T) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
