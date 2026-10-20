package executor

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/validation"
)

type Mode string

const (
	ModeUnary  Mode = "unary"
	ModeStream Mode = "stream"
)

type Spec struct {
	Name       string
	Mode       Mode
	Mutating   bool
	Privileged bool
	Timeout    time.Duration
	MaxBuffer  int
	Binary     Binary
	Build      func(map[string]any) ([]string, error)
	Describe   func(map[string]any) map[string]any
}
type BuiltOperation struct {
	Spec   Spec
	Args   map[string]any
	Argv   []string
	Binary Binary
}

const MiB = 1024 * 1024

var datastorePluginRepos = map[string]string{"postgres": "https://github.com/dokku/dokku-postgres.git", "redis": "https://github.com/dokku/dokku-redis.git", "mysql": "https://github.com/dokku/dokku-mysql.git", "mariadb": "https://github.com/dokku/dokku-mariadb.git"}

const letsencryptRepo = "https://github.com/dokku/dokku-letsencrypt.git"

func installPluginArg(a map[string]any) (map[string]any, error) {
	if a["plugin"] == "letsencrypt" {
		return map[string]any{"plugin": "letsencrypt"}, nil
	}
	return pluginArg(a)
}

func noArgs(a map[string]any) (map[string]any, error) {
	if len(a) != 0 {
		return nil, fmt.Errorf("unexpected arguments")
	}
	return map[string]any{}, nil
}
func appArg(a map[string]any) (map[string]any, error) {
	s, ok := a["app"].(string)
	if !ok {
		return nil, fmt.Errorf("app is required")
	}
	if err := validation.AppName(s); err != nil {
		return nil, err
	}
	return map[string]any{"app": s}, nil
}
func optAppArg(a map[string]any) (map[string]any, error) {
	if v, ok := a["app"]; ok && v != nil {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("app must be a string")
		}
		if err := validation.AppName(s); err != nil {
			return nil, err
		}
		return map[string]any{"app": s}, nil
	}
	if len(a) > 0 {
		return nil, fmt.Errorf("unexpected arguments")
	}
	return map[string]any{}, nil
}
func pluginArg(a map[string]any) (map[string]any, error) {
	s, ok := a["plugin"].(string)
	if !ok {
		return nil, fmt.Errorf("plugin is required")
	}
	if err := validation.Plugin(s); err != nil {
		return nil, err
	}
	return map[string]any{"plugin": s}, nil
}
func serviceArg(a map[string]any) (map[string]any, error) {
	out, err := pluginArg(a)
	if err != nil {
		return nil, err
	}
	n, ok := a["name"].(string)
	if !ok {
		return nil, fmt.Errorf("name is required")
	}
	if err := validation.AppName(n); err != nil {
		return nil, err
	}
	out["name"] = n
	return out, nil
}
func pluginAppName(a map[string]any) (map[string]any, error) {
	out, err := serviceArg(a)
	if err != nil {
		return nil, err
	}
	ap, ok := a["app"].(string)
	if !ok {
		return nil, fmt.Errorf("app is required")
	}
	if err := validation.AppName(ap); err != nil {
		return nil, err
	}
	out["app"] = ap
	return out, nil
}
func linesArg(a map[string]any, base map[string]any) (map[string]any, error) {
	n := 100
	if v, ok := a["lines"]; ok {
		switch x := v.(type) {
		case float64:
			if math.Trunc(x) != x || math.IsNaN(x) || math.IsInf(x, 0) || x < 1 || x > 1000 {
				return nil, fmt.Errorf("lines must be an integer from 1 to 1000")
			}
			n = int(x)
		case int:
			n = x
		default:
			return nil, fmt.Errorf("lines must be a number")
		}
	}
	if n < 1 || n > 1000 {
		return nil, fmt.Errorf("lines out of range")
	}
	base["lines"] = n
	return base, nil
}
func logsArg(a map[string]any) (map[string]any, error) {
	out, err := appArg(a)
	if err != nil {
		return nil, err
	}
	if p, ok := a["process"].(string); ok && p != "" {
		if err := validation.ProcessType(p); err != nil {
			return nil, err
		}
		out["process"] = p
	}
	return linesArg(a, out)
}
func domainsArg(a map[string]any) (map[string]any, error) {
	out, err := appArg(a)
	if err != nil {
		return nil, err
	}
	var raw []any
	switch v := a["domains"].(type) {
	case []any:
		raw = v
	case []string:
		for _, s := range v {
			raw = append(raw, s)
		}
	}
	if len(raw) == 0 || len(raw) > 20 {
		return nil, fmt.Errorf("domains are required")
	}
	ds := make([]string, len(raw))
	for i, v := range raw {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("domain must be string")
		}
		d, err := validation.Domain(s)
		if err != nil {
			return nil, err
		}
		ds[i] = d
	}
	out["domains"] = ds
	return out, nil
}
func configSetArg(a map[string]any) (map[string]any, error) {
	out, err := appArg(a)
	if err != nil {
		return nil, err
	}
	vars := map[string]string{}
	switch raw := a["vars"].(type) {
	case map[string]any:
		if len(raw) == 0 || len(raw) > 50 {
			return nil, fmt.Errorf("vars are required")
		}
		for k, v := range raw {
			if err := validation.EnvKey(k); err != nil {
				return nil, err
			}
			s, ok := v.(string)
			if !ok || strings.Contains(s, "\x00") || len(s) > 16*1024 {
				return nil, fmt.Errorf("invalid env value")
			}
			vars[k] = s
		}
	case map[string]string:
		if len(raw) == 0 || len(raw) > 50 {
			return nil, fmt.Errorf("vars are required")
		}
		for k, s := range raw {
			if err := validation.EnvKey(k); err != nil {
				return nil, err
			}
			if strings.Contains(s, "\x00") || len(s) > 16*1024 {
				return nil, fmt.Errorf("invalid env value")
			}
			vars[k] = s
		}
	default:
		return nil, fmt.Errorf("vars are required")
	}
	out["vars"] = vars
	out["restart"] = boolDefault(a["restart"], true)
	return out, nil
}
func configUnsetArg(a map[string]any) (map[string]any, error) {
	out, err := appArg(a)
	if err != nil {
		return nil, err
	}
	var raw []any
	switch v := a["keys"].(type) {
	case []any:
		raw = v
	case []string:
		for _, s := range v {
			raw = append(raw, s)
		}
	}
	if len(raw) == 0 || len(raw) > 50 {
		return nil, fmt.Errorf("keys are required")
	}
	keys := make([]string, len(raw))
	for i, v := range raw {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("key must be string")
		}
		if err := validation.EnvKey(s); err != nil {
			return nil, err
		}
		keys[i] = s
	}
	out["keys"] = keys
	out["restart"] = boolDefault(a["restart"], true)
	return out, nil
}
func scaleArg(a map[string]any) (map[string]any, error) {
	out, err := appArg(a)
	if err != nil {
		return nil, err
	}
	scale := map[string]int{}
	switch raw := a["scale"].(type) {
	case map[string]any:
		if len(raw) == 0 || len(raw) > 20 {
			return nil, fmt.Errorf("scale is required")
		}
		for k, v := range raw {
			if err := validation.ProcessType(k); err != nil {
				return nil, err
			}
			var n int
			switch x := v.(type) {
			case float64:
				if math.Trunc(x) != x || math.IsNaN(x) || math.IsInf(x, 0) || x < 0 || x > 100 {
					return nil, fmt.Errorf("scale must be an integer from 0 to 100")
				}
				n = int(x)
			case int:
				n = x
			default:
				return nil, fmt.Errorf("scale count invalid")
			}
			if n < 0 || n > 100 {
				return nil, fmt.Errorf("scale out of range")
			}
			scale[k] = n
		}
	case map[string]int:
		if len(raw) == 0 || len(raw) > 20 {
			return nil, fmt.Errorf("scale is required")
		}
		for k, n := range raw {
			if err := validation.ProcessType(k); err != nil {
				return nil, err
			}
			if n < 0 || n > 100 {
				return nil, fmt.Errorf("scale out of range")
			}
			scale[k] = n
		}
	default:
		return nil, fmt.Errorf("scale is required")
	}
	out["scale"] = scale
	return out, nil
}
func boolDefault(v any, d bool) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return d
}
func optApp(a map[string]any) []string {
	if s, ok := a["app"].(string); ok && s != "" {
		return []string{s}
	}
	return nil
}
func envPairs(vars map[string]string) []string {
	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+vars[k])
	}
	return out
}
func scalePairs(scale map[string]int) []string {
	keys := make([]string, 0, len(scale))
	for k := range scale {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, fmt.Sprintf("%s=%d", k, scale[k]))
	}
	return out
}
func ss(v any) string { return v.(string) }
func ii(v any) int    { return v.(int) }

var validators = map[string]func(map[string]any) (map[string]any, error){}
var Operations = map[string]Spec{}

func add(name string, mode Mode, mut bool, timeout time.Duration, max int, bin Binary, val func(map[string]any) (map[string]any, error), build func(map[string]any) []string) {
	validators[name] = val
	Operations[name] = Spec{Name: name, Mode: mode, Mutating: mut, Timeout: timeout, MaxBuffer: max, Binary: bin, Build: func(a map[string]any) ([]string, error) {
		v, err := val(a)
		if err != nil {
			return nil, err
		}
		return build(v), nil
	}, Describe: describeOperation}
}

// Only validated identifiers and key names belong in the executor audit trail.
func describeOperation(a map[string]any) map[string]any {
	out := map[string]any{}
	for _, key := range []string{"app", "plugin", "name", "process", "container", "key", "keys", "domains", "lines", "restart", "scale"} {
		if v, ok := a[key]; ok {
			out[key] = v
		}
	}
	if vars, ok := a["vars"].(map[string]string); ok {
		keys := make([]string, 0, len(vars))
		for key := range vars {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		out["keys"] = keys
	}
	return out
}
func init() {
	s := time.Second
	m := time.Minute
	add("version", ModeUnary, false, 10*s, MiB, "", noArgs, func(a map[string]any) []string { return []string{"version"} })
	add("report", ModeUnary, false, 60*s, 4*MiB, "", noArgs, func(a map[string]any) []string { return []string{"report"} })
	add("plugin.list", ModeUnary, false, 20*s, MiB, "", noArgs, func(a map[string]any) []string { return []string{"plugin:list"} })
	add("plugin.install", ModeStream, true, 15*m, 0, "", installPluginArg, func(a map[string]any) []string {
		p := ss(a["plugin"])
		repository := datastorePluginRepos[p]
		if p == "letsencrypt" {
			repository = letsencryptRepo
		}
		return []string{"plugin:install", repository, "--name", p}
	})
	add("plugin.enable", ModeUnary, true, 60*s, MiB, "", installPluginArg, func(a map[string]any) []string { return []string{"plugin:enable", ss(a["plugin"])} })
	add("letsencrypt.renewal.add", ModeUnary, true, 60*s, MiB, "", noArgs, func(map[string]any) []string { return []string{"letsencrypt:cron-job", "--add"} })
	for _, op := range []string{"plugin.install", "plugin.enable", "letsencrypt.renewal.add"} {
		spec := Operations[op]
		spec.Privileged = true
		Operations[op] = spec
	}
	add("apps.list", ModeUnary, false, 20*s, MiB, "", noArgs, func(a map[string]any) []string { return []string{"apps:list"} })
	add("apps.exists", ModeUnary, false, 20*s, MiB, "", appArg, func(a map[string]any) []string { return []string{"apps:exists", ss(a["app"])} })
	add("apps.create", ModeStream, true, 2*m, 0, "", appArg, func(a map[string]any) []string { return []string{"apps:create", ss(a["app"])} })
	add("apps.destroy", ModeStream, true, 10*m, 0, "", appArg, func(a map[string]any) []string { return []string{"apps:destroy", ss(a["app"]), "--force"} })
	add("ps.report", ModeUnary, false, 30*s, 2*MiB, "", optAppArg, func(a map[string]any) []string { return append([]string{"ps:report"}, optApp(a)...) })
	add("ps.scale.show", ModeUnary, false, 30*s, MiB, "", appArg, func(a map[string]any) []string { return []string{"ps:scale", ss(a["app"])} })
	add("ps.scale.set", ModeUnary, true, 10*m, 2*MiB, "", scaleArg, func(a map[string]any) []string {
		return append([]string{"ps:scale", ss(a["app"])}, scalePairs(a["scale"].(map[string]int))...)
	})
	add("ps.restart", ModeUnary, true, 10*m, 2*MiB, "", func(a map[string]any) (map[string]any, error) {
		o, e := appArg(a)
		if e != nil {
			return nil, e
		}
		if p, ok := a["process"].(string); ok && p != "" {
			if e := validation.ProcessType(p); e != nil {
				return nil, e
			}
			o["process"] = p
		}
		return o, nil
	}, func(a map[string]any) []string {
		r := []string{"ps:restart", ss(a["app"])}
		if p, ok := a["process"].(string); ok {
			r = append(r, p)
		}
		return r
	})
	for _, op := range []string{"ps.stop", "ps.start", "ps.rebuild"} {
		cmd := strings.Replace(op, ".", ":", 1)
		timeout, buffer := 10*m, 2*MiB
		if op == "ps.stop" {
			timeout, buffer = 5*m, MiB
		}
		if op == "ps.rebuild" {
			timeout, buffer = 15*m, 4*MiB
		}
		add(op, ModeUnary, true, timeout, buffer, "", appArg, func(c string) func(map[string]any) []string {
			return func(a map[string]any) []string { return []string{c, ss(a["app"])} }
		}(cmd))
	}
	add("config.show", ModeUnary, false, 30*s, 2*MiB, "", appArg, func(a map[string]any) []string { return []string{"config:show", ss(a["app"])} })
	add("config.get", ModeUnary, false, 30*s, MiB, "", func(a map[string]any) (map[string]any, error) {
		o, e := appArg(a)
		if e != nil {
			return nil, e
		}
		k, ok := a["key"].(string)
		if !ok {
			return nil, fmt.Errorf("key required")
		}
		if e := validation.EnvKey(k); e != nil {
			return nil, e
		}
		o["key"] = k
		return o, nil
	}, func(a map[string]any) []string { return []string{"config:get", ss(a["app"]), ss(a["key"])} })
	add("config.set", ModeUnary, true, 10*m, 2*MiB, "", configSetArg, func(a map[string]any) []string {
		args := []string{"config:set"}
		if !a["restart"].(bool) {
			args = append(args, "--no-restart")
		}
		args = append(args, ss(a["app"]))
		return append(args, envPairs(a["vars"].(map[string]string))...)
	})
	add("config.unset", ModeUnary, true, 10*m, 2*MiB, "", configUnsetArg, func(a map[string]any) []string {
		args := []string{"config:unset"}
		if !a["restart"].(bool) {
			args = append(args, "--no-restart")
		}
		args = append(args, ss(a["app"]))
		return append(args, a["keys"].([]string)...)
	})
	add("domains.report", ModeUnary, false, 30*s, 2*MiB, "", optAppArg, func(a map[string]any) []string { return append([]string{"domains:report"}, optApp(a)...) })
	for _, op := range []string{"domains.add", "domains.remove", "domains.set"} {
		cmd := strings.Replace(op, ".", ":", 1)
		add(op, ModeUnary, true, 2*m, MiB, "", domainsArg, func(c string) func(map[string]any) []string {
			return func(a map[string]any) []string { return append([]string{c, ss(a["app"])}, a["domains"].([]string)...) }
		}(cmd))
	}
	add("logs.tail", ModeUnary, false, 30*s, 8*MiB, "", logsArg, func(a map[string]any) []string {
		r := []string{"logs", ss(a["app"]), "-n", fmt.Sprint(ii(a["lines"]))}
		if p, ok := a["process"].(string); ok {
			r = append(r, "-p", p)
		}
		return r
	})
	add("logs.follow", ModeStream, false, 15*m, 0, "", logsArg, func(a map[string]any) []string {
		r := []string{"logs", ss(a["app"]), "-t", "-n", fmt.Sprint(ii(a["lines"]))}
		if p, ok := a["process"].(string); ok {
			r = append(r, "-p", p)
		}
		return r
	})
	add("service.list", ModeUnary, false, 30*s, MiB, "", pluginArg, func(a map[string]any) []string { return []string{ss(a["plugin"]) + ":list"} })
	add("service.create", ModeUnary, true, 10*m, 2*MiB, "", serviceArg, func(a map[string]any) []string { return []string{ss(a["plugin"]) + ":create", ss(a["name"])} })
	add("service.destroy", ModeStream, true, 5*m, 0, "", serviceArg, func(a map[string]any) []string {
		return []string{ss(a["plugin"]) + ":destroy", ss(a["name"]), "--force"}
	})
	add("service.info", ModeUnary, false, 30*s, MiB, "", serviceArg, func(a map[string]any) []string { return []string{ss(a["plugin"]) + ":info", ss(a["name"])} })
	for _, op := range []string{"service.link", "service.unlink"} {
		cmd := strings.TrimPrefix(op, "service.")
		add(op, ModeUnary, true, 10*m, 2*MiB, "", pluginAppName, func(c string) func(map[string]any) []string {
			return func(a map[string]any) []string {
				return []string{ss(a["plugin"]) + ":" + c, ss(a["name"]), ss(a["app"])}
			}
		}(cmd))
	}
	add("certs.report", ModeUnary, false, 30*s, 2*MiB, "", optAppArg, func(a map[string]any) []string { return append([]string{"certs:report"}, optApp(a)...) })
	add("letsencrypt.list", ModeUnary, false, 30*s, MiB, "", noArgs, func(a map[string]any) []string { return []string{"letsencrypt:list"} })
	add("letsencrypt.enable", ModeUnary, true, 5*m, 2*MiB, "", appArg, func(a map[string]any) []string { return []string{"letsencrypt:enable", ss(a["app"])} })
	add("letsencrypt.disable", ModeUnary, true, 2*m, MiB, "", appArg, func(a map[string]any) []string { return []string{"letsencrypt:disable", ss(a["app"])} })
	add("nginx.show-config", ModeUnary, false, 30*s, 4*MiB, "", appArg, func(a map[string]any) []string { return []string{"nginx:show-config", ss(a["app"])} })
	add("docker.version", ModeUnary, false, 15*s, MiB, BinaryDocker, noArgs, func(a map[string]any) []string { return []string{"version", "--format", "{{json .}}"} })
	add("docker.ps", ModeUnary, false, 30*s, 8*MiB, BinaryDocker, noArgs, func(a map[string]any) []string { return []string{"ps", "-a", "--no-trunc", "--format", "{{json .}}"} })
	add("docker.inspect", ModeUnary, false, 30*s, 8*MiB, BinaryDocker, func(a map[string]any) (map[string]any, error) {
		c, ok := a["container"].(string)
		if !ok {
			return nil, fmt.Errorf("container required")
		}
		if e := validation.ContainerRef(c); e != nil {
			return nil, e
		}
		return map[string]any{"container": c}, nil
	}, func(a map[string]any) []string { return []string{"inspect", ss(a["container"])} })
	add("docker.stats", ModeUnary, false, 30*s, 4*MiB, BinaryDocker, func(a map[string]any) (map[string]any, error) {
		o := map[string]any{}
		if c, ok := a["container"].(string); ok && c != "" {
			if e := validation.ContainerRef(c); e != nil {
				return nil, e
			}
			o["container"] = c
		}
		return o, nil
	}, func(a map[string]any) []string {
		r := []string{"stats", "--no-stream", "--format", "{{json .}}"}
		if c, ok := a["container"].(string); ok {
			r = append(r, c)
		}
		return r
	})
	for _, op := range []string{"docker.logs.tail", "docker.logs.follow"} {
		mode := ModeUnary
		timeout, buffer := 30*s, 8*MiB
		if strings.HasSuffix(op, "follow") {
			mode = ModeStream
			timeout, buffer = 15*m, 0
		}
		add(op, mode, false, timeout, buffer, BinaryDocker, func(a map[string]any) (map[string]any, error) {
			c, ok := a["container"].(string)
			if !ok {
				return nil, fmt.Errorf("container required")
			}
			if e := validation.ContainerRef(c); e != nil {
				return nil, e
			}
			return linesArg(a, map[string]any{"container": c})
		}, func(o string) func(map[string]any) []string {
			return func(a map[string]any) []string {
				if strings.HasSuffix(o, "follow") {
					return []string{"logs", "-f", "--tail", fmt.Sprint(ii(a["lines"])), ss(a["container"])}
				}
				return []string{"logs", "--tail", fmt.Sprint(ii(a["lines"])), ss(a["container"])}
			}
		}(op))
	}
	add("host.ss", ModeUnary, false, 15*s, 4*MiB, BinarySS, noArgs, func(a map[string]any) []string { return []string{"-tlnp"} })
}

func BuildOperation(op string, raw map[string]any) (BuiltOperation, error) {
	spec, ok := Operations[op]
	if !ok {
		return BuiltOperation{}, fmt.Errorf("operation is not allowed")
	}
	val := validators[op]
	args, err := val(raw)
	if err != nil {
		return BuiltOperation{}, err
	}
	for key, value := range raw {
		if _, ok := args[key]; !ok {
			return BuiltOperation{}, fmt.Errorf("unexpected or invalid argument")
		}
		if key == "restart" {
			if _, ok := value.(bool); !ok {
				return BuiltOperation{}, fmt.Errorf("restart must be a boolean")
			}
		}
	}
	argv, err := spec.Build(args)
	if err != nil {
		return BuiltOperation{}, err
	}
	bin := spec.Binary
	if bin == "" {
		bin = BinaryDokku
	}
	if err := AssertSafeArgv(argv, bin); err != nil {
		return BuiltOperation{}, err
	}
	return BuiltOperation{Spec: spec, Args: args, Argv: argv, Binary: bin}, nil
}

var dokkuCmdRE = regexp.MustCompile(`^[a-z][a-z0-9-]*(?::[a-z][a-z0-9-]*)?$`)
var dockerCmdRE = regexp.MustCompile(`^(?:version|ps|inspect|stats|logs)$`)

func AssertSafeArgv(argv []string, bin Binary) error {
	if len(argv) == 0 {
		return fmt.Errorf("empty argv")
	}
	switch bin {
	case BinaryDokku:
		if !dokkuCmdRE.MatchString(argv[0]) {
			return fmt.Errorf("invalid command name")
		}
	case BinaryDocker:
		if !dockerCmdRE.MatchString(argv[0]) {
			return fmt.Errorf("invalid docker subcommand")
		}
	case BinarySS:
		if len(argv) != 1 || argv[0] != "-tlnp" {
			return fmt.Errorf("invalid ss argv")
		}
	default:
		return fmt.Errorf("unknown binary")
	}
	for _, e := range argv {
		if e == "" || len(e) > 20000 || strings.Contains(e, "\x00") {
			return fmt.Errorf("invalid argv element")
		}
	}
	return nil
}
