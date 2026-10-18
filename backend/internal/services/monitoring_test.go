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
	b, err := json.Marshal(testMetrics(t))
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

const metricsSample = `@@OS@@
Linux
@@HOST@@
remote.example
@@RELEASE@@
6.8.0
@@LOAD@@
0.4 0.5 0.6 1/100 100
@@UPTIME@@
1234.5 1000
@@MEM@@
MemTotal: 1000 kB
MemAvailable: 400 kB
@@CPUINFO@@
model name: Test CPU
@@NPROC@@
8
@@STAT1@@
cpu 100 0 0 100 0 0 0 0 0 0
@@STAT2@@
cpu 150 0 0 150 0 0 0 0 0 0
@@DF_ROOT@@
Filesystem 1024-blocks Used Available Capacity Mounted on
/dev/root 1000 300 700 30% /
@@DF_DOKKU@@
Filesystem 1024-blocks Used Available Capacity Mounted on
/dev/root 1000 300 700 30% /var/lib/dokku
`

func testMetrics(t *testing.T) SystemMetrics {
	t.Helper()
	m, err := parseMetricsProbe(metricsSample)
	if err != nil {
		t.Fatal(err)
	}
	return m
}
func TestRemoteMetricsParsingAndUnavailable(t *testing.T) {
	m := testMetrics(t)
	if m.Host != "remote.example" || m.CPU.Cores != 8 || m.CPU.Usage != 50 || m.Memory.UsagePercent != 60 || len(m.Disk) != 1 || m.Disk[0].TotalBytes != 1024000 {
		t.Fatalf("bad probe result %#v", m)
	}
	for _, bad := range []string{"", "@@OS@@\nDarwin", "@@OS@@\nLinux"} {
		if _, err := parseMetricsProbe(bad); err == nil {
			t.Fatal("accepted unsupported metrics")
		}
	}
}
