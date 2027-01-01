package desktop

import (
	"fmt"
	"strings"
	"time"

	"servwatch/internal/report"
)

// failure describes a server we got no report from.
func (server Server) failure() string {
	if server.ReportFile != "" {
		return "not reporting"
	}
	return "can't reach it"
}

// Status is what we know about one server right now.
type Status struct {
	Server Server
	Report report.Report
	Err    error // set when the server could not be reached
}

type Color int

const (
	Gray Color = iota // nothing to show yet
	Green
	Yellow
	Red
)

// Level is the name the window and the top bar panel use for a color.
func (color Color) Level() string {
	switch color {
	case Green:
		return "ok"
	case Yellow:
		return "warning"
	case Red:
		return "critical"
	}
	return "checking"
}

// Color is red when something is down or a server can't be reached.
func (status Status) Color() Color {
	if status.Err != nil {
		return Red
	}

	if status.Report.CollectedAt.IsZero() {
		return Gray
	}

	color := Green
	for _, problem := range status.Report.Problems {
		if problem.Level == report.Critical {
			return Red
		}
		color = Yellow
	}
	return color
}

// WorstColor decides the color of the top bar icon.
func WorstColor(statuses []Status) Color {
	worst := Gray
	for _, status := range statuses {
		worst = max(worst, status.Color())
	}
	return worst
}

// notInstalled is what the server's shell answers when there is no servwatch.
const notInstalled = "command not found"

// NeedsInstall is true when we can log in, but servwatch is not on the server.
func (status Status) NeedsInstall() bool {
	return status.Err != nil && strings.Contains(status.Err.Error(), notInstalled)
}

// Short says how the server is doing in a few words.
func (status Status) Short() string {
	if status.NeedsInstall() {
		return "not installed yet"
	}
	if status.Err != nil {
		return status.Server.failure()
	}
	if status.Report.CollectedAt.IsZero() {
		return "checking…"
	}

	problems := status.Report.Problems
	switch len(problems) {
	case 0:
		return "all good"
	case 1:
		return problems[0].Message
	}
	return fmt.Sprintf("%d problems", len(problems))
}

// restartGap is larger than the small differences between two readings of the boot time.
const restartGap = time.Minute

// Changes returns what is worth a notification since the last check.
func Changes(before, now Status) []string {
	name := now.Server.Name

	if now.Err != nil {
		if before.Err != nil {
			return nil
		}
		return []string{fmt.Sprintf("%s: %s, %s", name, now.Server.failure(), now.Err)}
	}

	var changes []string
	if before.Err != nil {
		changes = append(changes, name+": reachable again")
	}

	hadReport := !before.Report.BootedAt.IsZero()
	if hadReport && now.Report.BootedAt.Sub(before.Report.BootedAt) > restartGap {
		changes = append(changes, name+": the server restarted")
	}

	known := map[string]bool{}
	for _, problem := range before.Report.Problems {
		known[problem.Key] = true
	}
	for _, problem := range now.Report.Problems {
		if !known[problem.Key] {
			changes = append(changes, fmt.Sprintf("%s: %s", name, problem.Message))
		}
	}
	return changes
}

// Remember keeps the last report while a server can't be reached, so that
// its old problems are not announced again when it comes back.
func Remember(before, now Status) Status {
	if now.Err != nil {
		now.Report = before.Report
	}
	return now
}
