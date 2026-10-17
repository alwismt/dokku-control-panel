package validation

import (
	"fmt"
	"regexp"
	"strings"
)

var appNameRE = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var processTypeRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
var envKeyRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
var containerRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
var domainRE = regexp.MustCompile(`^(?:\*\.)?(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var serviceNameRE = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

func AppName(v string) error {
	if !appNameRE.MatchString(v) {
		return fmt.Errorf("invalid app name")
	}
	return nil
}
func ProcessType(v string) error {
	if !processTypeRE.MatchString(v) {
		return fmt.Errorf("invalid process type")
	}
	return nil
}
func EnvKey(v string) error {
	if !envKeyRE.MatchString(v) || strings.HasPrefix(strings.ToUpper(v), "DOKKU_") {
		return fmt.Errorf("invalid env key")
	}
	return nil
}
func ContainerRef(v string) error {
	if !containerRE.MatchString(v) {
		return fmt.Errorf("invalid container reference")
	}
	return nil
}
func Domain(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	if len(v) < 3 || len(v) > 253 || !domainRE.MatchString(v) {
		return "", fmt.Errorf("invalid domain")
	}
	tld := v[strings.LastIndex(v, ".")+1:]
	if !regexp.MustCompile(`[a-z]`).MatchString(tld) {
		return "", fmt.Errorf("invalid domain")
	}
	return v, nil
}
func Plugin(v string) error {
	switch v {
	case "postgres", "redis", "mysql", "mariadb":
		return nil
	default:
		return fmt.Errorf("invalid plugin")
	}
}
func ServiceName(v string) error {
	if !serviceNameRE.MatchString(v) {
		return fmt.Errorf("invalid service name")
	}
	return nil
}
