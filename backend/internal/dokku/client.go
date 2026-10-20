package dokku

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/alwismt/dokku-control-panel/backend/internal/security"
)

type ExecResult struct {
	Ok         bool
	ExitCode   *int
	Stdout     string
	Stderr     string
	TimedOut   bool
	Truncated  bool
	DurationMs int64
}

type RequestMeta struct {
	RequestID string
	Actor     string
	ServerID  string
}

type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

// ExecutorError preserves capability errors instead of reporting a disconnected host.
func ExecutorError(err error) *Error {
	var de *Error
	if errors.As(err, &de) {
		return &Error{Code: de.Code, Message: security.SafeErrorMessage(de, "Executor unavailable")}
	}
	return &Error{Code: "EXECUTOR_UNAVAILABLE", Message: security.SafeErrorMessage(err, "Executor unavailable")}
}

func FailureToError(op string, result ExecResult) *Error {
	if result.TimedOut {
		return &Error{Code: "TIMEOUT", Message: "Operation " + op + " timed out"}
	}
	if result.Truncated {
		return &Error{Code: "FAILED", Message: "Output of " + op + " exceeded the size limit"}
	}
	detail := security.RedactSecretsInText(CleanErrorText(result.Stderr + "\n" + result.Stdout))
	classification := detail
	// Config commands may echo arbitrary values, including values with non-secret key names.
	// Never use their output as an error message sent to the browser or audit log.
	if strings.HasPrefix(op, "config.") {
		detail = ""
	}
	msg := detail
	if msg == "" {
		msg = "Operation " + op + " failed"
	}
	if len(msg) > 300 {
		msg = msg[:300]
	}
	if matched, _ := regexp.MatchString(`(?i)does not exist|not found|no such|unknown (app|service)`, classification); matched {
		if matched, _ := regexp.MatchString(`(?i)command .*not found|is not a dokku command`, classification); matched {
			return &Error{Code: "PLUGIN_MISSING", Message: msg}
		}
		return &Error{Code: "NOT_FOUND", Message: msg}
	}
	if matched, _ := regexp.MatchString(`(?i)already (taken|exists|in use)`, classification); matched {
		return &Error{Code: "ALREADY_EXISTS", Message: msg}
	}
	if matched, _ := regexp.MatchString(`(?i)is not a dokku command`, classification); matched {
		return &Error{Code: "PLUGIN_MISSING", Message: msg}
	}
	return &Error{Code: "FAILED", Message: msg}
}

type ExecFunc func(ctx context.Context, op string, args map[string]any, meta RequestMeta) (ExecResult, error)

func RunOp(ctx context.Context, exec ExecFunc, op string, args map[string]any, meta RequestMeta) (string, error) {
	res, err := exec(ctx, op, args, meta)
	if err != nil {
		return "", ExecutorError(err)
	}
	if !res.Ok {
		return "", FailureToError(op, res)
	}
	return res.Stdout, nil
}

func RunOpCombined(ctx context.Context, exec ExecFunc, op string, args map[string]any, meta RequestMeta) (string, error) {
	res, err := exec(ctx, op, args, meta)
	if err != nil {
		return "", ExecutorError(err)
	}
	if !res.Ok {
		return "", FailureToError(op, res)
	}
	return res.Stdout + "\n" + res.Stderr, nil
}

func RunOpRaw(ctx context.Context, exec ExecFunc, op string, args map[string]any, meta RequestMeta) (ExecResult, error) {
	res, err := exec(ctx, op, args, meta)
	if err != nil {
		return ExecResult{}, ExecutorError(err)
	}
	return res, nil
}

func HTTPStatus(err error) int {
	de, ok := err.(*Error)
	if !ok {
		return 500
	}
	switch de.Code {
	case "VALIDATION":
		return 400
	case "NOT_FOUND":
		return 404
	case "ALREADY_EXISTS":
		return 409
	case "PLUGIN_MISSING", "SSH_SHELL_REQUIRED":
		return 422
	case "TIMEOUT":
		return 504
	case "EXECUTOR_UNAVAILABLE":
		return 503
	default:
		return 502
	}
}

func IsDisconnected(err error) bool {
	de, ok := err.(*Error)
	if !ok {
		return false
	}
	if de.Code == "EXECUTOR_UNAVAILABLE" || de.Code == "TIMEOUT" {
		return true
	}
	return de.Code == "FAILED" && regexp.MustCompile(`(?i)spawn|ENOENT|EACCES|executor|socket|ECONN|docker daemon|SSH |timed out`).MatchString(de.Message)
}

func EnsureAppName(app string) (string, error) {
	if err := ValidateAppName(app); err != nil {
		return "", &Error{Code: "VALIDATION", Message: err.Error()}
	}
	return app, nil
}
