package httpx

import (
	"encoding/json"
	"testing"
)

func TestSettledEmptySliceKeepsDataKey(t *testing.T) {
	s := Settle(func() ([]string, error) { return []string{}, nil })
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["data"]; !ok {
		t.Fatalf("data key missing for empty slice: %s", b)
	}
	arr, ok := m["data"].([]any)
	if !ok || len(arr) != 0 {
		t.Fatalf("expected empty array data, got %#v", m["data"])
	}
}
