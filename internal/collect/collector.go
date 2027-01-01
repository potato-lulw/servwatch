// Package collect looks at the server and builds a report. It only ever reads.
package collect

import (
	"os"
	"time"

	"servwatch/internal/config"
	"servwatch/internal/report"
)

// Collector remembers what it saw last time, so it can measure CPU use
// and read only the new lines in each log.
type Collector struct {
	settings     config.Config
	lastCPUTimes cpuTimes
	logs         []*logFollower
}

func New(settings config.Config) *Collector {
	collector := &Collector{settings: settings}
	for _, log := range settings.Logs {
		collector.logs = append(collector.logs, newLogFollower(log))
	}
	return collector
}

func (collector *Collector) Collect() (report.Report, error) {
	now := time.Now()
	current := report.Report{
		CollectedAt: now,
		Apps:        []report.App{},
		Logs:        []report.Log{},
	}

	hostname, err := os.Hostname()
	if err != nil {
		return current, err
	}
	current.Hostname = hostname

	cpuTimesNow, bootedAt, err := readCPUTimes()
	if err != nil {
		return current, err
	}
	current.BootedAt = bootedAt

	// The first report shows average CPU use since boot, because there is no earlier reading.
	current.Health, err = readHealth(collector.lastCPUTimes, cpuTimesNow)
	if err != nil {
		return current, err
	}
	collector.lastCPUTimes = cpuTimesNow

	processes, err := readProcesses(bootedAt)
	if err != nil {
		return current, err
	}

	apps := collector.settings.Apps
	current.Ports, err = readPorts(processes, apps)
	if err != nil {
		return current, err
	}

	for _, app := range apps {
		appReport := report.App{
			Name:    app.Name,
			Workers: countWorkers(app, apps, processes),
		}
		if app.DatabaseURL != "" {
			appReport.Jobs = readJobs(app.DatabaseURL)
		}
		current.Apps = append(current.Apps, appReport)
	}

	for _, log := range collector.logs {
		current.Logs = append(current.Logs, log.read(now))
	}

	current.Problems = findProblems(current, collector.settings.ErrorsPerHourWarning)
	return current, nil
}

// CountRunningWorkers is used by setup to suggest how many workers to expect.
func CountRunningWorkers(app config.App, apps []config.App) (int, error) {
	_, bootedAt, err := readCPUTimes()
	if err != nil {
		return 0, err
	}

	processes, err := readProcesses(bootedAt)
	if err != nil {
		return 0, err
	}
	return countWorkers(app, apps, processes).Running, nil
}
