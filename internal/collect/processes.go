package collect

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"servwatch/internal/config"
)

// Linux reports process start times in hundredths of a second since boot.
const ticksPerSecond = 100

type process struct {
	pid       int
	name      string
	arguments []string
	startedAt time.Time
	// folder is empty when the agent is not allowed to see it.
	folder string
}

func readProcesses(bootedAt time.Time) ([]process, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}

	var processes []process
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue // not a process folder
		}

		found, err := readProcess(pid, bootedAt)
		if err != nil {
			continue // the process ended while we were looking
		}
		processes = append(processes, found)
	}
	return processes, nil
}

func readProcess(pid int, bootedAt time.Time) (process, error) {
	processFolder := filepath.Join("/proc", strconv.Itoa(pid))

	stat, err := os.ReadFile(filepath.Join(processFolder, "stat"))
	if err != nil {
		return process{}, err
	}

	commandLine, err := os.ReadFile(filepath.Join(processFolder, "cmdline"))
	if err != nil {
		return process{}, err
	}

	// This fails without permission, which leaves the folder empty.
	folder, _ := os.Readlink(filepath.Join(processFolder, "cwd"))

	name, startedAt := parseProcessStat(string(stat), bootedAt)
	return process{
		pid:       pid,
		name:      name,
		arguments: parseCommandLine(string(commandLine)),
		startedAt: startedAt,
		folder:    folder,
	}, nil
}

// parseProcessStat reads a line like: 1234 (puma 5.6.5) S 1 1234 ...
// The name can contain spaces and brackets, so we look for the last bracket.
func parseProcessStat(stat string, bootedAt time.Time) (string, time.Time) {
	const startTimeField = 19 // counted from the first field after the name

	nameStart := strings.Index(stat, "(")
	nameEnd := strings.LastIndex(stat, ")")
	if nameStart < 0 || nameEnd < nameStart {
		return "", time.Time{}
	}

	name := stat[nameStart+1 : nameEnd]
	fields := strings.Fields(stat[nameEnd+1:])
	if len(fields) <= startTimeField {
		return name, time.Time{}
	}

	ticks, _ := strconv.ParseInt(fields[startTimeField], 10, 64)
	sinceBoot := time.Duration(ticks) * time.Second / ticksPerSecond
	return name, bootedAt.Add(sinceBoot)
}

// parseCommandLine splits on the zero bytes Linux puts between arguments.
// Programs that rename themselves, like delayed_job, leave one argument with spaces.
func parseCommandLine(commandLine string) []string {
	withSpaces := strings.ReplaceAll(commandLine, "\x00", " ")
	return strings.Fields(withSpaces)
}

// appFor returns the name of the app this process runs in, or "" if there is none.
func appFor(running process, apps []config.App) string {
	for _, app := range apps {
		if isInside(running.folder, app.Path) {
			return app.Name
		}
	}
	return ""
}

func isInside(folder, appPath string) bool {
	if folder == "" {
		return false
	}

	// Capistrano apps live in <app>/current, which links to <app>/releases/<date>.
	// A process started before the last deploy is still in an older release.
	if filepath.Base(appPath) == "current" {
		appPath = filepath.Dir(appPath)
	}

	realPath, err := filepath.EvalSymlinks(appPath)
	if err != nil {
		realPath = appPath
	}

	return isSameOrBelow(folder, appPath) || isSameOrBelow(folder, realPath)
}

func isSameOrBelow(folder, parent string) bool {
	parent = filepath.Clean(parent)
	return folder == parent || strings.HasPrefix(folder, parent+"/")
}
