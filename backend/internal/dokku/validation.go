package dokku

import "github.com/alwismt/dokku-control-panel/backend/internal/validation"

func ValidateAppName(v string) error                 { return validation.AppName(v) }
func ValidateProcessType(v string) error             { return validation.ProcessType(v) }
func ValidateEnvKey(v string) error                  { return validation.EnvKey(v) }
func ValidateContainerRef(v string) error            { return validation.ContainerRef(v) }
func ValidateDomain(v string) (string, error)        { return validation.Domain(v) }
func ValidatePlugin(v string) error                  { return validation.Plugin(v) }
func ValidateServiceName(v string) error             { return validation.ServiceName(v) }
