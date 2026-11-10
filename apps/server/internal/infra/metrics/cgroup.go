package metrics

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// unlimitedBytes 超过该值的 cgroup 内存限额视为未限制（v1 未限制时为接近 2^63 的值）。
const unlimitedBytes = uint64(1) << 60

// cgroupReader 读取容器 cgroup 的 CPU / 内存限额与用量；无限额或读取失败时返回 ok=false。
type cgroupReader struct {
	root      string
	v2        bool
	prevUsage uint64 // CPU 累计用量（微秒）
	prevAt    time.Time
	hasPrev   bool
}

func newCgroupReader(root string) *cgroupReader {
	if root == "" {
		root = "/sys/fs/cgroup"
	}
	r := &cgroupReader{root: root}
	if _, err := os.Stat(filepath.Join(root, "cgroup.controllers")); err == nil {
		r.v2 = true
	}
	return r
}

func (r *cgroupReader) readFile(rel ...string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(append([]string{r.root}, rel...)...))
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(b)), true
}

func parseUint(s string) (uint64, bool) {
	v, err := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	return v, err == nil
}

// memory 返回容器内存用量与限额（字节）；用量已扣除可回收的 inactive file 缓存。
func (r *cgroupReader) memory() (used, limit uint64, ok bool) {
	var limS, curS, statFile, inactiveKey string
	if r.v2 {
		limS, curS, statFile, inactiveKey = "memory.max", "memory.current", "memory.stat", "inactive_file"
	} else {
		limS, curS, statFile, inactiveKey = "memory/memory.limit_in_bytes", "memory/memory.usage_in_bytes", "memory/memory.stat", "total_inactive_file"
	}
	ls, ok1 := r.readFile(limS)
	cs, ok2 := r.readFile(curS)
	if !ok1 || !ok2 || ls == "max" {
		return 0, 0, false
	}
	limit, ok1 = parseUint(ls)
	used, ok2 = parseUint(cs)
	if !ok1 || !ok2 || limit == 0 || limit >= unlimitedBytes {
		return 0, 0, false
	}
	if st, ok := r.readFile(statFile); ok {
		for _, line := range strings.Split(st, "\n") {
			f := strings.Fields(line)
			if len(f) == 2 && f[0] == inactiveKey {
				if v, ok := parseUint(f[1]); ok && v < used {
					used -= v
				}
			}
		}
	}
	return used, limit, true
}

// cpuLimitCores 返回 CPU 限额（核数）。
func (r *cgroupReader) cpuLimitCores() (float64, bool) {
	if r.v2 {
		s, ok := r.readFile("cpu.max")
		f := strings.Fields(s)
		if !ok || len(f) != 2 || f[0] == "max" {
			return 0, false
		}
		quota, e1 := strconv.ParseFloat(f[0], 64)
		period, e2 := strconv.ParseFloat(f[1], 64)
		if e1 != nil || e2 != nil || quota <= 0 || period <= 0 {
			return 0, false
		}
		return quota / period, true
	}
	qs, ok1 := r.readFile("cpu/cpu.cfs_quota_us")
	ps, ok2 := r.readFile("cpu/cpu.cfs_period_us")
	if !ok1 || !ok2 {
		return 0, false
	}
	quota, e1 := strconv.ParseFloat(qs, 64)
	period, e2 := strconv.ParseFloat(ps, 64)
	if e1 != nil || e2 != nil || quota <= 0 || period <= 0 {
		return 0, false
	}
	return quota / period, true
}

func (r *cgroupReader) cpuUsageMicros() (uint64, bool) {
	if r.v2 {
		st, ok := r.readFile("cpu.stat")
		if !ok {
			return 0, false
		}
		for _, line := range strings.Split(st, "\n") {
			f := strings.Fields(line)
			if len(f) == 2 && f[0] == "usage_usec" {
				return parseUint(f[1])
			}
		}
		return 0, false
	}
	s, ok := r.readFile("cpuacct/cpuacct.usage") // 纳秒
	if !ok {
		return 0, false
	}
	ns, ok := parseUint(s)
	return ns / 1000, ok
}

// cpuPercent 以容器 CPU 限额为分母的使用率（%）；首次调用只建立基线，返回 ok=false。
func (r *cgroupReader) cpuPercent(now time.Time) (float64, bool) {
	cores, ok := r.cpuLimitCores()
	if !ok {
		return 0, false
	}
	usage, ok := r.cpuUsageMicros()
	if !ok {
		return 0, false
	}
	prevUsage, prevAt, had := r.prevUsage, r.prevAt, r.hasPrev
	r.prevUsage, r.prevAt, r.hasPrev = usage, now, true
	dt := now.Sub(prevAt).Seconds()
	if !had || dt <= 0 || usage < prevUsage {
		return 0, false
	}
	pct := float64(usage-prevUsage) / 1e6 / (dt * cores) * 100
	if pct > 100 {
		pct = 100
	}
	return pct, true
}
