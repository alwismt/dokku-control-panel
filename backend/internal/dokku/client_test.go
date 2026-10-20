package dokku

import (
	"context"
	"fmt"
	"testing"
)

func TestExecutorCapabilityErrorPreservedByAllAdapters(t *testing.T) {
	ctx := context.Background()
	execute := func(context.Context, string, map[string]any, RequestMeta) (ExecResult, error) {
		return ExecResult{}, fmt.Errorf("wrapped: %w", &Error{Code: "SSH_SHELL_REQUIRED", Message: "Shell access is required"})
	}
	_, standard := RunOp(ctx, execute, "docker.ps", nil, RequestMeta{})
	_, combined := RunOpCombined(ctx, execute, "docker.ps", nil, RequestMeta{})
	_, raw := RunOpRaw(ctx, execute, "docker.ps", nil, RequestMeta{})
	for _, err := range []error{standard, combined, raw} {
		de, ok := err.(*Error)
		if !ok || de.Code != "SSH_SHELL_REQUIRED" || de.Message != "Shell access is required" || IsDisconnected(err) || HTTPStatus(err) != 422 {
			t.Fatalf("capability error was misclassified: %v", err)
		}
	}
}
