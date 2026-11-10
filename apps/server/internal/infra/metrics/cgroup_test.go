package metrics

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, root, name, content string) {
	t.Helper()
	p := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCgroupV2LimitedMemoryAndCPU(t *testing.T) {
	root := t.TempDir()
	write(t, root, "cgroup.controllers", "cpu memory")
	write(t, root, "memory.max", "2147483648\n")
	write(t, root, "memory.current", "1610612736\n")
	write(t, root, "memory.stat", "anon 1\ninactive_file 0\n")
	write(t, root, "cpu.max", "200000 100000\n")
	write(t, root, "cpu.stat", "usage_usec 1000000\n")
	r := newCgroupReader(root)
	used, limit, ok := r.memory()
	if !ok || used != 1610612736 || limit != 2147483648 {
		t.Fatalf("内存读取错误: %d %d %v", used, limit, ok)
	}
	t0 := time.Now()
	if _, ok := r.cpuPercent(t0); ok {
		t.Fatal("首次只建立基线")
	}
	write(t, root, "cpu.stat", "usage_usec 3000000\n") // 2s CPU 时间 / 2 核 / 4s
	pct, ok := r.cpuPercent(t0.Add(4 * time.Second))
	if !ok || pct < 24.9 || pct > 25.1 {
		t.Fatalf("CPU 使用率应约 25%%: %v %v", pct, ok)
	}
}

func TestCgroupV2Unlimited(t *testing.T) {
	root := t.TempDir()
	write(t, root, "cgroup.controllers", "cpu memory")
	write(t, root, "memory.max", "max\n")
	write(t, root, "memory.current", "100\n")
	write(t, root, "cpu.max", "max 100000\n")
	r := newCgroupReader(root)
	if _, _, ok := r.memory(); ok {
		t.Fatal("无内存限额应返回 ok=false")
	}
	if _, ok := r.cpuPercent(time.Now()); ok {
		t.Fatal("无 CPU 限额应返回 ok=false")
	}
}

func TestCgroupV1(t *testing.T) {
	root := t.TempDir()
	write(t, root, "memory/memory.limit_in_bytes", "1073741824\n")
	write(t, root, "memory/memory.usage_in_bytes", "536870912\n")
	write(t, root, "memory/memory.stat", "total_inactive_file 268435456\n")
	r := newCgroupReader(root)
	used, limit, ok := r.memory()
	if !ok || used != 268435456 || limit != 1073741824 {
		t.Fatalf("v1 内存读取错误: %d %d %v", used, limit, ok)
	}
	write(t, root, "memory/memory.limit_in_bytes", "9223372036854771712\n")
	if _, _, ok := r.memory(); ok {
		t.Fatal("v1 超大限额应视为未限制")
	}
}

func TestCgroupMissingFiles(t *testing.T) {
	r := newCgroupReader(t.TempDir())
	if _, _, ok := r.memory(); ok {
		t.Fatal("检测失败应返回 ok=false")
	}
}
