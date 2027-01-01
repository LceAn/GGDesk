//go:build !windows

package main

func machineMetrics() (cpuTimes, SystemMetrics) {
	return cpuTimes{}, SystemMetrics{CPU: -1, Memory: -1, Minutes: -1}
}
