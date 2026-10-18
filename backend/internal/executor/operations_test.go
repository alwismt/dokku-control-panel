package executor

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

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

// Golden cases captured from the removed Node executor preserve its wire contract.
func TestNodeOperationParity(t *testing.T) {
	data, err := os.ReadFile("testdata/operations.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Op        string
		Args      map[string]any
		Argv      []string
		Binary    Binary
		Mode      Mode
		TimeoutMs int64
		MaxBuffer int
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) != len(Operations) {
		t.Fatal("golden cases do not cover the operation registry")
	}
	for _, tc := range cases {
		t.Run(tc.Op, func(t *testing.T) {
			b, err := BuildOperation(tc.Op, tc.Args)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(b.Argv, tc.Argv) || b.Binary != tc.Binary || b.Spec.Mode != tc.Mode || b.Spec.Timeout.Milliseconds() != tc.TimeoutMs || b.Spec.MaxBuffer != tc.MaxBuffer {
				t.Fatalf("Node contract differs: got %#v, expected %#v", b, tc)
			}
		})
	}
}
