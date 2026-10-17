package executor

import "testing"

func TestBuildOperationRejectsBadApp(t *testing.T) {
	if _, err := BuildOperation("apps.create", map[string]any{"app": "--bad"}); err == nil {
		t.Fatal("expected validation error")
	}
}
func TestBuildConfigSet(t *testing.T) {
	b, err := BuildOperation("config.set", map[string]any{"app": "web", "vars": map[string]any{"FOO": "bar"}, "restart": false})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"config:set", "--no-restart", "web", "FOO=bar"}
	if len(b.Argv) != len(want) {
		t.Fatalf("argv %#v", b.Argv)
	}
	for i := range want {
		if b.Argv[i] != want[i] {
			t.Fatalf("argv %#v", b.Argv)
		}
	}
}
