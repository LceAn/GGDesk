package main

import (
	"sync"
	"time"
)

const monitorKey = "ggdesk.monitor:system"

// CPU is -1 until two comparable samples exist. The client displays no
// percentage instead of a misleading zero during warm-up.
type SystemMetrics struct {
	CPU     int    `json:"cpu"`
	Memory  int    `json:"memory"`
	UsedMB  uint64 `json:"usedMB"`
	TotalMB uint64 `json:"totalMB"`
	Minutes int64  `json:"minutes"`
}

type cpuTimes struct{ idle, total uint64 }
type metricSample struct {
	sync.Mutex
	last  time.Time
	cpu   cpuTimes
	value SystemMetrics
}

var monitorData metricSample

func processorUsage(prev, current cpuTimes) int {
	if prev.total == 0 || current.total <= prev.total || current.idle < prev.idle {
		return -1
	}
	total, idle := current.total-prev.total, current.idle-prev.idle
	if idle > total {
		return -1
	}
	return int(float64(total-idle)/float64(total)*100 + .5)
}

func (s *metricSample) sample(now time.Time) SystemMetrics {
	s.Lock()
	defer s.Unlock()
	gap := now.Sub(s.last)
	if gap >= 0 && gap < 800*time.Millisecond {
		return s.value
	}
	times, m := machineMetrics()
	m.CPU = -1
	if gap > 0 && gap < 10*time.Second {
		m.CPU = processorUsage(s.cpu, times)
	}
	s.cpu, s.last, s.value = times, now, m
	return m
}

func (a *App) GetSystemMetrics() (SystemMetrics, error) {
	if err := a.requireExtension("ggdesk.monitor"); err != nil {
		return SystemMetrics{}, err
	}
	return monitorData.sample(time.Now()), nil
}
