package metrics

import (
	"os"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

// Source 宿主机指标数据源；任一方法在当前平台不可用时返回 error，采样器会把对应字段置为不可用。
type Source interface {
	CPUPercent() (float64, error) // 宿主机整体 CPU 使用率（距上次调用）
	LoadAvg() (l1, l5, l15 float64, err error)
	Memory() (used, total uint64, err error)
	Swap() (used, total uint64, err error)
	DiskPercent() (float64, error)
	NetBytes() (rx, tx uint64, err error)
	NumFDs() (int, error)
}

// gopsutilSource 基于 gopsutil 的跨平台数据源。
type gopsutilSource struct {
	diskPath string
	proc     *process.Process
}

func NewGopsutilSource() Source {
	s := &gopsutilSource{diskPath: "/"}
	if p, err := process.NewProcess(int32(os.Getpid())); err == nil {
		s.proc = p
	}
	return s
}

func (s *gopsutilSource) CPUPercent() (float64, error) {
	v, err := cpu.Percent(0, false)
	if err != nil || len(v) == 0 {
		return 0, err
	}
	return v[0], nil
}

func (s *gopsutilSource) LoadAvg() (float64, float64, float64, error) {
	a, err := load.Avg()
	if err != nil {
		return 0, 0, 0, err
	}
	return a.Load1, a.Load5, a.Load15, nil
}

func (s *gopsutilSource) Memory() (uint64, uint64, error) {
	v, err := mem.VirtualMemory()
	if err != nil {
		return 0, 0, err
	}
	return v.Total - v.Available, v.Total, nil
}

func (s *gopsutilSource) Swap() (uint64, uint64, error) {
	v, err := mem.SwapMemory()
	if err != nil {
		return 0, 0, err
	}
	return v.Used, v.Total, nil
}

func (s *gopsutilSource) DiskPercent() (float64, error) {
	u, err := disk.Usage(s.diskPath)
	if err != nil {
		return 0, err
	}
	return u.UsedPercent, nil
}

func (s *gopsutilSource) NetBytes() (uint64, uint64, error) {
	v, err := net.IOCounters(false)
	if err != nil || len(v) == 0 {
		return 0, 0, err
	}
	return v[0].BytesRecv, v[0].BytesSent, nil
}

func (s *gopsutilSource) NumFDs() (int, error) {
	if s.proc == nil {
		return 0, os.ErrInvalid
	}
	n, err := s.proc.NumFDs()
	return int(n), err
}
