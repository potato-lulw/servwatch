package collect

import (
	"fmt"

	"servwatch/internal/report"
)

const (
	diskWarning   = 90
	diskCritical  = 95
	memoryWarning = 90
	// A load of 2 per CPU means as much work is waiting as is being done.
	loadPerCPUWarning = 2
)

// findProblems decides what is worth telling someone about.
func findProblems(current report.Report, errorsPerHourWarning int) []report.Problem {
	problems := findHealthProblems(current.Health)

	for _, app := range current.Apps {
		problems = append(problems, findAppProblems(app)...)
	}
	for _, log := range current.Logs {
		problems = append(problems, findLogProblems(log, errorsPerHourWarning)...)
	}
	return problems
}

func findHealthProblems(health report.Health) []report.Problem {
	problems := []report.Problem{}

	if health.DiskPercent >= diskWarning {
		level := report.Warning
		if health.DiskPercent >= diskCritical {
			level = report.Critical
		}
		message := fmt.Sprintf("disk is %.0f%% full", health.DiskPercent)
		problems = append(problems, report.Problem{Key: "disk", Level: level, Message: message})
	}

	if health.MemoryPercent >= memoryWarning {
		message := fmt.Sprintf("memory is %.0f%% used", health.MemoryPercent)
		problems = append(problems, report.Problem{Key: "memory", Level: report.Warning, Message: message})
	}

	if health.LoadAverage >= float64(health.CPUCount*loadPerCPUWarning) {
		message := fmt.Sprintf("CPU is overloaded (load %.1f on %d CPUs)", health.LoadAverage, health.CPUCount)
		problems = append(problems, report.Problem{Key: "load", Level: report.Warning, Message: message})
	}
	return problems
}

func findAppProblems(app report.App) []report.Problem {
	var problems []report.Problem
	workers := app.Workers

	if workers.Error != "" {
		problems = append(problems, report.Problem{
			Key:     app.Name + "/workers-unknown",
			Level:   report.Warning,
			Message: fmt.Sprintf("%s: can't count workers, %s", app.Name, workers.Error),
		})
	} else if workers.Running < workers.Expected {
		level := report.Warning
		if workers.Running == 0 {
			level = report.Critical
		}
		problems = append(problems, report.Problem{
			Key:     app.Name + "/workers",
			Level:   level,
			Message: fmt.Sprintf("%s: %d of %d workers running", app.Name, workers.Running, workers.Expected),
		})
	}

	if app.Jobs == nil {
		return problems
	}
	if app.Jobs.Error != "" {
		problems = append(problems, report.Problem{
			Key:     app.Name + "/jobs-unknown",
			Level:   report.Warning,
			Message: fmt.Sprintf("%s: can't count failed jobs, %s", app.Name, app.Jobs.Error),
		})
	} else if app.Jobs.FailedLastHour > 0 {
		noun := "jobs"
		if app.Jobs.FailedLastHour == 1 {
			noun = "job"
		}
		problems = append(problems, report.Problem{
			Key:     app.Name + "/jobs",
			Level:   report.Warning,
			Message: fmt.Sprintf("%s: %d %s failed in the last hour", app.Name, app.Jobs.FailedLastHour, noun),
		})
	}
	return problems
}

func findLogProblems(log report.Log, errorsPerHourWarning int) []report.Problem {
	if log.Error != "" {
		message := fmt.Sprintf("%s log: %s", log.Name, log.Error)
		return []report.Problem{{Key: log.Path + "/unreadable", Level: report.Warning, Message: message}}
	}

	if log.ErrorsLastHour >= errorsPerHourWarning {
		message := fmt.Sprintf("%s log: %d errors in the last hour", log.Name, log.ErrorsLastHour)
		return []report.Problem{{Key: log.Path + "/errors", Level: report.Warning, Message: message}}
	}
	return nil
}
