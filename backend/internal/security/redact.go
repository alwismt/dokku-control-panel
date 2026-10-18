package security

import (
	"encoding/json"
	"regexp"
	"strings"
)

const Redacted = "[redacted]"
const Mask = "********"

var sensitiveKey = regexp.MustCompile(`(?i)pass(word|phrase)?|secret|token|api[-_]?key|private[-_]?key|credential|authorization|cookie|dsn|connection[-_]?string|session`)
var urlCreds = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)([^\s/:@]+):([^\s/@]+)@`)
var bearer = regexp.MustCompile(`(?i)\b(Bearer|Basic)\s+[A-Za-z0-9._~+/=-]{8,}`)
var envSecret = regexp.MustCompile(`(?i)\b([A-Za-z0-9_]*(?:PASS(?:WORD)?|SECRET|TOKEN|API_?KEY|PRIVATE_?KEY|CREDENTIAL)[A-Za-z0-9_]*)\s*[=:]\s*(?:"[^"\r\n]*"|'[^'\r\n]*'|\S+)`)
var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

func IsSensitiveKey(key string) bool {
	k := strings.ToLower(key)
	return sensitiveKey.MatchString(key) || k == "value" || k == "values" || k == "env" || k == "envvars" || k == "config"
}
func RedactSecretsInText(s string) string {
	s = urlCreds.ReplaceAllString(s, `${1}${2}:`+Mask+`@`)
	s = bearer.ReplaceAllString(s, `$1 `+Mask)
	return envSecret.ReplaceAllString(s, `$1=`+Mask)
}
func StripANSI(s string) string { return strings.ReplaceAll(ansi.ReplaceAllString(s, ""), "\r", "") }
func SafeErrorMessage(err error, fallback string) string {
	msg := fallback
	if err != nil {
		msg = err.Error()
	}
	cleaned := strings.TrimSpace(regexp.MustCompile(`\s+`).ReplaceAllString(RedactSecretsInText(StripANSI(msg)), " "))
	if cleaned == "" {
		return fallback
	}
	if len(cleaned) > 300 {
		return cleaned[:300] + "..."
	}
	return cleaned
}

func SanitizeMetadata(v any) any { return sanitize(v, 0) }
func sanitize(v any, depth int) any {
	if v == nil {
		return nil
	}
	if depth >= 4 {
		return "[truncated]"
	}
	switch x := v.(type) {
	case string:
		if len(x) > 500 {
			x = x[:500] + "..."
		}
		return RedactSecretsInText(x)
	case bool, int, int64, float64, float32:
		return x
	case map[string]any:
		out := map[string]any{}
		i := 0
		for k, val := range x {
			if i >= 50 {
				break
			}
			if IsSensitiveKey(k) {
				out[k] = Redacted
			} else {
				out[k] = sanitize(val, depth+1)
			}
			i++
		}
		return out
	case []any:
		if len(x) > 50 {
			x = x[:50]
		}
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = sanitize(val, depth+1)
		}
		return out
	case []string:
		values := make([]any, len(x))
		for i, value := range x {
			values[i] = value
		}
		return sanitize(values, depth)
	default:
		return nil
	}
}
func SerializeMetadata(v any) *string {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(SanitizeMetadata(v))
	if err != nil || string(b) == "null" || string(b) == "{}" {
		return nil
	}
	s := string(b)
	if len(s) > 4000 {
		s = `{"truncated":true}`
	}
	return &s
}
