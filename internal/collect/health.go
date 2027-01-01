package collect

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"servwatch/internal/report"
)

// cpuTimes holds the CPU counters Linux has kept since boot.
type cpuTimes struct {
	idle  float64
	total float64
}

func readHealth(before, after cpuTimes) (report.Health, error) {
	health := report.Health{
		CPUPercent: cpuPercent(before, after),
		CPUCount:   runtime.NumCPU(),
	}

	memoryInfo, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return health, err
	}
	health.MemoryPercent = memoryPercent(string(memoryInfo))

	health.DiskPercent, err = diskPercent("/")
	if err != nil {
		return health, err
	}

	loadAverages, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return health, err
	}
	_, err = fmt.Sscan(strings.Fields(string(loadAverages))[1], &health.LoadAverage)
	return health, err
}

// readCPUTimes also returns the boot time, because both are in /proc/stat.
func readCPUTimes() (cpuTimes, time.Time, error) {
	content, err := os.ReadFile("/proc/stat")
	if err != nil {
		return cpuTimes{}, time.Time{}, err
	}

	times, bootedAt := parseStat(string(content))
	return times, bootedAt, nil
}

func parseStat(content string) (cpuTimes, time.Time) {
	var times cpuTimes
	var bootedAt time.Time

	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}

		switch fields[0] {
		case "cpu":
			times = parseCPUFields(fields[1:])
		case "btime":
			seconds, _ := strconv.ParseInt(fields[1], 10, 64)
			bootedAt = time.Unix(seconds, 0)
		}
	}
	return times, bootedAt
}

// The fields are: user nice system idle iowait irq softirq steal guest guest_nice.
// The two guest fields are skipped because user and nice already include them.
func parseCPUFields(fields []string) cpuTimes {
	const idleField, ioWaitField, fieldCount = 3, 4, 8

	var times cpuTimes
	for index, field := range fields {
		if index >= fieldCount {
			break
		}

		value, _ := strconv.ParseFloat(field, 64)
		times.total += value
		if index == idleField || index == ioWaitField {
			times.idle += value
		}
	}
	return times
}

func cpuPercent(before, after cpuTimes) float64 {
	total := after.total - before.total
	idle := after.idle - before.idle
	if total <= 0 {
		return 0
	}
	return 100 * (total - idle) / total
}

func memoryPercent(memoryInfo string) float64 {
	var total, available float64

	for _, line := range strings.Split(memoryInfo, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}

		switch fields[0] {
		case "MemTotal:":
			total, _ = strconv.ParseFloat(fields[1], 64)
		case "MemAvailable:":
			available, _ = strconv.ParseFloat(fields[1], 64)
		}
	}

	if total == 0 {
		return 0
	}
	return 100 * (total - available) / total
}

// diskPercent matches what `df` shows, which leaves out space reserved for root.
func diskPercent(path string) (float64, error) {
	var disk syscall.Statfs_t
	if err := syscall.Statfs(path, &disk); err != nil {
		return 0, err
	}

	used := float64(disk.Blocks - disk.Bfree)
	usable := used + float64(disk.Bavail)
	return 100 * used / usable, nil
}
