package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"servwatch/internal/report"
)

const (
	fetchTimeout = 30 * time.Second
	oldestReport = 3 * time.Minute
)

// Fetch gets the latest report from one server.
func Fetch(server Server) (report.Report, error) {
	if server.ReportFile != "" {
		return readReportFile(server.ReportFile)
	}
	return fetchOverSSH(server.Host)
}

func readReportFile(path string) (report.Report, error) {
	latest, err := report.Load(path)
	if err != nil {
		return latest, err
	}

	if time.Since(latest.CollectedAt) > oldestReport {
		return latest, errors.New("the report is old, is the service running?")
	}
	return latest, nil
}

// fetchOverSSH runs one fixed command. BatchMode means ssh fails instead of
// asking for a password, and unknown host keys are never accepted silently.
func fetchOverSSH(host string) (report.Report, error) {
	var latest report.Report

	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()

	command := exec.CommandContext(ctx, "ssh",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=10",
		"--", host, "servwatch", "report")

	var output, errorOutput bytes.Buffer
	command.Stdout = &output
	command.Stderr = &errorOutput

	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return latest, errors.New("no answer in time")
		}
		message := lastLine(errorOutput.String())
		if message == "" {
			message = err.Error()
		}
		return latest, errors.New(message)
	}

	if err := json.Unmarshal(output.Bytes(), &latest); err != nil {
		return latest, fmt.Errorf("the answer was not a report: %w", err)
	}
	return latest, nil
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return lines[len(lines)-1]
}
