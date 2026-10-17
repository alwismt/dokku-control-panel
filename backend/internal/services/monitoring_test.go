package services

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

func TestSystemMetricsJSONMatchesSPA(t *testing.T) {
	b, err := json.Marshal(GetSystemMetrics())
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["disks"]; !ok {
		t.Fatalf("expected disks key, got %v", m)
	}
	if _, ok := m["platform"]; !ok {
		t.Fatalf("expected platform key, got %v", m)
	}
	if _, ok := m["collectedAt"]; !ok {
		t.Fatalf("expected collectedAt key, got %v", m)
	}
	mem, _ := m["memory"].(map[string]any)
	if _, ok := mem["usedPercent"]; !ok {
		t.Fatalf("expected memory.usedPercent, got %v", mem)
	}
	disks, _ := m["disks"].([]any)
	if len(disks) == 0 {
		t.Fatal("expected at least one disk on darwin/linux fallback")
	}
	d0, _ := disks[0].(map[string]any)
	if _, ok := d0["usedPercent"]; !ok {
		t.Fatalf("expected disks[].usedPercent, got %v", d0)
	}
}
