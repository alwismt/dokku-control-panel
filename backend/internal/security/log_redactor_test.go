package security

import (
	"strings"
	"testing"
)

func TestLogRedactorSplitSecretsAndStreams(t *testing.T) {
	var out strings.Builder
	r := NewLogRedactor(func(s string) { out.WriteString(s) })
	r.Write("stdout", "API_TO")
	r.Write("stderr", "safe error\n")
	r.Write("stdout", "KEN=\"super secret value\"\npostgres://user:")
	r.Write("stdout", "database-password@db/app\n")
	r.Write("stderr", "PASSWORD=final-secret")
	r.Flush()
	s := out.String()
	for _, secret := range []string{"super secret value", "database-password", "final-secret"} {
		if strings.Contains(s, secret) {
			t.Fatalf("leaked %s in %s", secret, s)
		}
	}
	if !strings.Contains(s, "safe error") || !strings.Contains(s, "API_TOKEN=********") {
		t.Fatal(s)
	}
	r.Write("stdout", strings.Repeat("x", 20001))
	r.Write("stdout", "SECRET=huge-secret\nsafe\n")
	r.Flush()
	if strings.Contains(out.String(), "huge-secret") || !strings.Contains(out.String(), "safe\n") {
		t.Fatal("oversized line handling failed")
	}
}
