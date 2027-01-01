package collect

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"servwatch/internal/config"
	"servwatch/internal/report"
)

func countWorkers(app config.App, apps []config.App, processes []process) report.Workers {
	workers := report.Workers{Expected: app.ExpectedWorkers}
	savedPIDs := readPIDFiles(app.Path)
	unknownWorkers := 0

	for _, running := range processes {
		if !isWorker(running) {
			continue
		}

		isOnlyApp := len(apps) == 1
		belongsToApp := isInside(running.folder, app.Path) || slices.Contains(savedPIDs, running.pid)

		if belongsToApp || (isOnlyApp && running.folder == "") {
			workers.Running++
		} else if running.folder == "" && !isInAnyPIDFile(running.pid, apps) {
			unknownWorkers++
		}
	}

	// Some workers could belong to this app, so a low count may be wrong.
	if unknownWorkers > 0 && workers.Running < app.ExpectedWorkers {
		workers.Error = "no permission to see which app some workers belong to"
	}
	return workers
}

// isWorker recognises both ways delayed_job runs: a background process that
// renamed itself to delayed_job.0, and `ruby bin/delayed_job run` or `rake jobs:work`.
func isWorker(running process) bool {
	if len(running.arguments) == 0 {
		return false
	}

	program := filepath.Base(running.arguments[0])
	if strings.HasPrefix(program, "delayed_job") {
		isShortCommand := slices.ContainsFunc(running.arguments[1:], isControlCommand)
		return program != "delayed_job_monitor" && !isShortCommand
	}

	if !strings.HasPrefix(program, "ruby") {
		return false
	}
	for index, argument := range running.arguments[1:] {
		if argument == "jobs:work" {
			return true
		}
		if filepath.Base(argument) == "delayed_job" {
			argumentsAfter := running.arguments[index+2:]
			return !slices.ContainsFunc(argumentsAfter, isControlCommand)
		}
	}
	return false
}

// These commands manage workers and then exit. They are not workers themselves.
func isControlCommand(argument string) bool {
	return slices.Contains([]string{"start", "stop", "restart", "reload", "status", "zap"}, argument)
}

func isInAnyPIDFile(pid int, apps []config.App) bool {
	return slices.ContainsFunc(apps, func(app config.App) bool {
		return slices.Contains(readPIDFiles(app.Path), pid)
	})
}

// readPIDFiles returns the process numbers delayed_job saved when it started.
func readPIDFiles(appPath string) []int {
	paths, _ := filepath.Glob(filepath.Join(appPath, "tmp/pids/delayed_job*.pid"))

	var pids []int
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			continue
		}

		pid, err := strconv.Atoi(strings.TrimSpace(string(content)))
		if err == nil {
			pids = append(pids, pid)
		}
	}
	return pids
}
