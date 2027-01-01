// Package report describes the data the agent collects from one server.
// This is everything that ever leaves the server.
package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type Level string

const (
	Warning  Level = "warning"
	Critical Level = "critical"
)

type Report struct {
	Hostname    string    `json:"hostname"`
	CollectedAt time.Time `json:"collected_at"`
	BootedAt    time.Time `json:"booted_at"`
	Health      Health    `json:"health"`
	Ports       []Port    `json:"ports"`
	Apps        []App     `json:"apps"`
	Logs        []Log     `json:"logs"`
	Problems    []Problem `json:"problems"`
}

type Health struct {
	CPUPercent    float64 `json:"cpu_percent"`
	MemoryPercent float64 `json:"memory_percent"`
	DiskPercent   float64 `json:"disk_percent"`
	LoadAverage   float64 `json:"load_average"` // over the last 5 minutes
	CPUCount      int     `json:"cpu_count"`
}

type Port struct {
	Number int  `json:"number"`
	Public bool `json:"public"` // false when only this server can connect to it
	// The fields below are empty when the agent is not allowed to see the process.
	Process   string     `json:"process,omitempty"`
	PID       int        `json:"pid,omitempty"`
	App       string     `json:"app,omitempty"`
	StartedAt *time.Time `json:"started_at,omitempty"`
}

type App struct {
	Name    string  `json:"name"`
	Workers Workers `json:"workers"`
	Jobs    *Jobs   `json:"jobs,omitempty"` // nil when no database was set up
}

// When Error is set, the numbers next to it are unknown, not zero.

type Workers struct {
	Running  int    `json:"running"`
	Expected int    `json:"expected"`
	Error    string `json:"error,omitempty"`
}

type Jobs struct {
	Failed         int    `json:"failed"`
	FailedLastHour int    `json:"failed_last_hour"`
	Waiting        int    `json:"waiting"`
	Error          string `json:"error,omitempty"`
}

type Log struct {
	Name           string       `json:"name"`
	Path           string       `json:"path"`
	WatchingSince  time.Time    `json:"watching_since"`
	ErrorsLastHour int          `json:"errors_last_hour"`
	TopErrors      []ErrorGroup `json:"top_errors"`
	Error          string       `json:"error,omitempty"`
}

type ErrorGroup struct {
	Message string `json:"message"`
	Count   int    `json:"count"`
}

type Problem struct {
	// Key stays the same while a problem lasts, even if the numbers in Message change.
	Key     string `json:"key"`
	Level   Level  `json:"level"`
	Message string `json:"message"`
}

// Save replaces the file in one step, so a reader never sees half a report.
func Save(path string, current Report) error {
	content, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		return err
	}

	temporaryPath := filepath.Join(filepath.Dir(path), ".report.tmp")
	if err := os.WriteFile(temporaryPath, content, 0o640); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}

func Load(path string) (Report, error) {
	var saved Report

	content, err := os.ReadFile(path)
	if err != nil {
		return saved, err
	}

	if err := json.Unmarshal(content, &saved); err != nil {
		return saved, fmt.Errorf("%s is not a valid report: %w", path, err)
	}
	return saved, nil
}
