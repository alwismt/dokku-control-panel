package api

import (
	"reflect"
	"testing"
)

func TestParseBulkEnvMatchesDialogFormat(t *testing.T) {
	got, err := parseBulkEnv("# comment\n\nNODE_ENV=production\nexport API_TOKEN=secret\nQUOTED=\"with spaces\"\nURL=https://example.test/?x=a=b\nSINGLE='literal value'")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"NODE_ENV":  "production",
		"API_TOKEN": "secret",
		"QUOTED":    "with spaces",
		"URL":       "https://example.test/?x=a=b",
		"SINGLE":    "literal value",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseBulkEnv() = %#v, want %#v", got, want)
	}
}

func TestParseBulkEnvRejectsMalformedLine(t *testing.T) {
	if _, err := parseBulkEnv("GOOD=value\nnot-a-pair"); err == nil || err.Error() != "Line 2: expected KEY=value" {
		t.Fatalf("parseBulkEnv() error = %v", err)
	}
}

func TestRestartValue(t *testing.T) {
	for _, tc := range []struct {
		input any
		want  bool
	}{
		{nil, true}, {true, true}, {false, false}, {"on", true}, {"off", false}, {"true", true}, {"false", false},
	} {
		if got := restartValue(tc.input); got != tc.want {
			t.Errorf("restartValue(%v) = %v, want %v", tc.input, got, tc.want)
		}
	}
}
