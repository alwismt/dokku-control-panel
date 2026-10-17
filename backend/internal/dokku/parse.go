package dokku

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/alwismt/dokku-control-panel/backend/internal/security"
)

var header = regexp.MustCompile(`^=====>\s*(.*)$`)
var infoArrow = regexp.MustCompile(`^----->\s?`)

func Lines(text string) []string {
	raw := strings.Split(security.StripANSI(text), "\n")
	out := make([]string, len(raw))
	for i, l := range raw {
		out[i] = strings.TrimSuffix(l, "\r")
	}
	return out
}
func NormalizeKey(key string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(key)), " "))
}
func ParseReport(text string) map[string]map[string]string {
	blocks := map[string]map[string]string{}
	var cur map[string]string
	kv := regexp.MustCompile(`^\s+([^:]+?):\s*(.*)$`)
	for _, raw := range Lines(text) {
		if m := header.FindStringSubmatch(raw); m != nil {
			name := ""
			f := strings.Fields(strings.TrimSpace(m[1]))
			if len(f) > 0 {
				name = f[0]
			}
			cur = map[string]string{}
			blocks[name] = cur
			continue
		}
		if m := kv.FindStringSubmatch(raw); m != nil && cur != nil {
			cur[NormalizeKey(m[1])] = strings.TrimSpace(m[2])
		}
	}
	return blocks
}
func ParseKeyValues(text string) map[string]string {
	out := map[string]string{}
	kv := regexp.MustCompile(`^\s*([A-Za-z][^:]*?):\s*(.*)$`)
	for _, raw := range Lines(text) {
		if header.MatchString(raw) {
			continue
		}
		if m := kv.FindStringSubmatch(raw); m != nil {
			out[NormalizeKey(m[1])] = strings.TrimSpace(m[2])
		}
	}
	return out
}
func ParseNameList(text string) []string {
	var names []string
	for _, raw := range Lines(text) {
		line := strings.TrimSpace(raw)
		if line == "" || header.MatchString(line) || infoArrow.MatchString(line) || strings.HasPrefix(line, "!") || strings.HasPrefix(strings.ToLower(line), "there are no ") {
			continue
		}
		names = append(names, strings.Fields(line)[0])
	}
	return names
}
func ParseBool(v string) bool { return strings.ToLower(strings.TrimSpace(v)) == "true" }
func ParseWords(v string) []string {
	var out []string
	for _, w := range strings.Fields(v) {
		if w != "-" {
			out = append(out, w)
		}
	}
	return out
}
func ParseInteger(v string) *int {
	v = strings.TrimSpace(v)
	if !regexp.MustCompile(`^\d+$`).MatchString(v) {
		return nil
	}
	n, _ := strconv.Atoi(v)
	return &n
}

type Scale struct {
	Type     string
	Quantity int
}

func ParseScale(text string) []Scale {
	re := regexp.MustCompile(`^(?:----->\s*)?([a-z0-9][a-z0-9_-]*)\s+(\d+)\s*$`)
	var out []Scale
	for _, raw := range Lines(text) {
		if m := re.FindStringSubmatch(strings.TrimSpace(raw)); m != nil && m[1] != "proctype" {
			n, _ := strconv.Atoi(m[2])
			out = append(out, Scale{m[1], n})
		}
	}
	return out
}
func ParseConfigKeys(text string) []string {
	re := regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*):(?:\s|$)`)
	set := map[string]bool{}
	for _, raw := range Lines(text) {
		if header.MatchString(raw) {
			continue
		}
		if m := re.FindStringSubmatch(raw); m != nil {
			set[m[1]] = true
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

type Plugin struct {
	Name, Version, Description string
	Enabled                    bool
}

func ParsePluginList(text string) []Plugin {
	re := regexp.MustCompile(`^\s*(\S+)\s+(\S+)\s+(enabled|disabled)\s*(.*)$`)
	var out []Plugin
	for _, raw := range Lines(text) {
		if m := re.FindStringSubmatch(raw); m != nil {
			out = append(out, Plugin{m[1], m[2], strings.TrimSpace(m[4]), m[3] == "enabled"})
		}
	}
	return out
}

type LetsEncryptRow struct {
	App                                            string
	ExpiresAt, TimeBeforeExpiry, TimeBeforeRenewal *string
}

func ParseVersion(text string) string {
	m := regexp.MustCompile(`(\d+\.\d+\.\d+(?:[-+.][0-9A-Za-z.-]+)?)`).FindStringSubmatch(security.StripANSI(text))
	if m == nil {
		return ""
	}
	return m[1]
}
func CleanErrorText(text string) string {
	var lines []string
	bang := regexp.MustCompile(`^\s*!\s*`)
	for _, l := range Lines(text) {
		l = strings.TrimSpace(infoArrow.ReplaceAllString(bang.ReplaceAllString(l, ""), ""))
		if l != "" {
			lines = append(lines, l)
		}
	}
	if len(lines) > 3 {
		lines = lines[len(lines)-3:]
	}
	return strings.Join(lines, " ")
}
