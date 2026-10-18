package services

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/executor"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

type SystemMetrics struct {
	CPU         CPUMetrics    `json:"cpu"`
	Memory      MemoryMetrics `json:"memory"`
	Disk        []DiskMetrics `json:"disks"`
	Uptime      float64       `json:"uptimeSeconds"`
	Host        string        `json:"hostname"`
	Platform    string        `json:"platform"`
	Release     string        `json:"release"`
	CollectedAt string        `json:"collectedAt"`
	LoadAverage []float64     `json:"loadAverage"`
}
type CPUMetrics struct {
	Cores  int     `json:"cores"`
	Usage  float64 `json:"usagePercent"`
	Model  string  `json:"model"`
	Load1  float64 `json:"load1"`
	Load5  float64 `json:"load5"`
	Load15 float64 `json:"load15"`
}
type MemoryMetrics struct {
	TotalBytes     uint64  `json:"totalBytes"`
	UsedBytes      uint64  `json:"usedBytes"`
	AvailableBytes uint64  `json:"availableBytes"`
	UsagePercent   float64 `json:"usedPercent"`
}
type DiskMetrics struct {
	Mount        string  `json:"mount"`
	TotalBytes   uint64  `json:"totalBytes"`
	UsedBytes    uint64  `json:"usedBytes"`
	UsagePercent float64 `json:"usedPercent"`
	Filesystem   string  `json:"filesystem"`
}

// This fixed probe contains no request data. Keep in sync with the legacy Linux collector.
const metricsProbe = `echo @@OS@@; uname -s
 echo @@HOST@@; (hostname -f 2>/dev/null || hostname)
 echo @@RELEASE@@; uname -r
 echo @@LOAD@@; cat /proc/loadavg
 echo @@UPTIME@@; cat /proc/uptime
 echo @@MEM@@; cat /proc/meminfo
 echo @@CPUINFO@@; (grep -m1 '^model name' /proc/cpuinfo || grep -m1 '^Hardware' /proc/cpuinfo || grep -m1 '^Model' /proc/cpuinfo || echo 'model name: unknown')
 echo @@NPROC@@; (nproc 2>/dev/null || grep -c '^processor' /proc/cpuinfo)
 echo @@STAT1@@; head -n1 /proc/stat
 sleep 0.25
 echo @@STAT2@@; head -n1 /proc/stat
 echo @@DF_ROOT@@; df -kP /
 echo @@DF_DOKKU@@; df -kP /var/lib/dokku 2>/dev/null || true`

func GetSystemMetrics() (SystemMetrics, error) {
	return localMetrics(context.Background())
}
func localMetrics(ctx context.Context) (SystemMetrics, error) {
	res := executor.NewRunner("/bin/sh").RunContext(ctx, executor.RunSpec{Argv: []string{"-c", metricsProbe}, Timeout: 25 * time.Second, MaxBuffer: 512 * 1024})
	return metricsResult(res)
}
func GetActiveSystemMetrics(ctx context.Context, exec *executor.Executor) (SystemMetrics, error) {
	id := serverctx.ServerID(ctx)
	if exec.Mode(id) == "fixtures" {
		return SystemMetrics{CPU: CPUMetrics{Cores: 4, Usage: 12, Model: "Fixture CPU"}, Memory: MemoryMetrics{TotalBytes: 16 << 30, UsedBytes: 8 << 30, AvailableBytes: 8 << 30, UsagePercent: 50}, Disk: []DiskMetrics{{Mount: "/", TotalBytes: 500 << 30, UsedBytes: 200 << 30, UsagePercent: 40, Filesystem: "fixture"}}, Host: "fixture", Platform: "linux", Release: "fixture", LoadAverage: []float64{0.4, 0.5, 0.6}, CollectedAt: time.Now().UTC().Format(time.RFC3339)}, nil
	}
	if id == serverctx.LocalServerID {
		return localMetrics(ctx)
	}
	res, err := exec.RunProbe(ctx, id, executor.BuildRemoteCommand("/bin/sh", []string{"-c", metricsProbe}), 25*time.Second, 512*1024)
	if err != nil {
		return SystemMetrics{}, &dokku.Error{Code: "EXECUTOR_UNAVAILABLE", Message: err.Error()}
	}
	return metricsResult(res)
}
func metricsResult(res executor.ExecResult) (SystemMetrics, error) {
	if !res.Ok {
		return SystemMetrics{}, dokku.FailureToError("system.metrics", dokku.ExecResult{Ok: res.Ok, Stderr: res.Stderr, TimedOut: res.TimedOut, Truncated: res.Truncated})
	}
	return parseMetricsProbe(res.Stdout)
}
func parseMetricsProbe(stdout string) (SystemMetrics, error) {
	sections := map[string]string{}
	current := ""
	for _, line := range strings.Split(stdout, "\n") {
		marker := strings.TrimSpace(line)
		if strings.HasPrefix(marker, "@@") && strings.HasSuffix(marker, "@@") {
			current = marker
			continue
		}
		if current != "" {
			sections[current] += line + "\n"
		}
	}
	section := func(key string) string { return strings.TrimSpace(sections["@@"+key+"@@"]) }
	if strings.ToLower(section("OS")) != "linux" {
		return SystemMetrics{}, fmt.Errorf("Host metrics require Linux; metrics unavailable for this host")
	}
	m := SystemMetrics{Host: section("HOST"), Platform: "linux", Release: section("RELEASE"), CollectedAt: time.Now().UTC().Format(time.RFC3339), Disk: []DiskMetrics{}, LoadAverage: []float64{0, 0, 0}}
	mem := map[string]uint64{}
	for _, line := range strings.Split(section("MEM"), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 {
			n, _ := strconv.ParseUint(f[1], 10, 64)
			mem[strings.TrimSuffix(f[0], ":")] = n * 1024
		}
	}
	total := mem["MemTotal"]
	if total == 0 {
		return SystemMetrics{}, fmt.Errorf("Could not parse host memory metrics")
	}
	avail, ok := mem["MemAvailable"]
	if !ok {
		avail = mem["MemFree"] + mem["Buffers"] + mem["Cached"]
	}
	if avail > total {
		avail = total
	}
	used := total - avail
	m.Memory = MemoryMetrics{TotalBytes: total, UsedBytes: used, AvailableBytes: avail, UsagePercent: float64(used) / float64(total) * 100}
	m.CPU.Cores, _ = strconv.Atoi(section("NPROC"))
	if m.CPU.Cores < 1 {
		return SystemMetrics{}, fmt.Errorf("Could not parse host CPU metrics")
	}
	model := strings.SplitN(section("CPUINFO"), ":", 2)
	m.CPU.Model = strings.TrimSpace(model[len(model)-1])
	cpuTicks := func(key string) (idle, total float64) {
		f := strings.Fields(section(key))
		if len(f) < 5 || f[0] != "cpu" {
			return
		}
		for i, v := range f[1:] {
			n, _ := strconv.ParseFloat(v, 64)
			total += n
			if i == 3 || i == 4 {
				idle += n
			}
			if i == 7 {
				break
			}
		}
		return
	}
	i1, t1 := cpuTicks("STAT1")
	i2, t2 := cpuTicks("STAT2")
	if t2 > t1 {
		m.CPU.Usage = max(0, min(100, (1-(i2-i1)/(t2-t1))*100))
	}
	for i, v := range strings.Fields(section("LOAD")) {
		if i >= 3 {
			break
		}
		m.LoadAverage[i], _ = strconv.ParseFloat(v, 64)
	}
	m.CPU.Load1, m.CPU.Load5, m.CPU.Load15 = m.LoadAverage[0], m.LoadAverage[1], m.LoadAverage[2]
	if f := strings.Fields(section("UPTIME")); len(f) > 0 {
		m.Uptime, _ = strconv.ParseFloat(f[0], 64)
	}
	for _, key := range []string{"DF_ROOT", "DF_DOKKU"} {
		lines := strings.Split(section(key), "\n")
		if len(lines) < 2 {
			continue
		}
		f := strings.Fields(lines[len(lines)-1])
		n := len(f)
		if n < 6 {
			continue
		}
		total, e1 := strconv.ParseUint(f[n-5], 10, 64)
		used, e2 := strconv.ParseUint(f[n-4], 10, 64)
		if e1 != nil || e2 != nil || total == 0 {
			continue
		}
		fs := strings.Join(f[:n-5], " ")
		if len(m.Disk) > 0 && m.Disk[0].Filesystem == fs && m.Disk[0].TotalBytes == total*1024 {
			continue
		}
		mount := "/"
		if key == "DF_DOKKU" {
			mount = "/var/lib/dokku"
		}
		m.Disk = append(m.Disk, DiskMetrics{Mount: mount, Filesystem: fs, TotalBytes: total * 1024, UsedBytes: used * 1024, UsagePercent: float64(used) / float64(total) * 100})
	}
	return m, nil
}
