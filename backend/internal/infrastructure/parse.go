package infrastructure

import (
	"encoding/json"
	"strings"
)

// Minimal Docker `ps --format {{json .}}` line parser (NDJSON).
func ParseDockerPS(stdout string) []map[string]any {
	var out []map[string]any
	for _, line := range strings.Split(stdout, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var obj map[string]any
		if json.Unmarshal([]byte(line), &obj) == nil {
			out = append(out, obj)
		}
	}
	if out == nil {
		out = []map[string]any{}
	}
	return out
}
