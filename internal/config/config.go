// Package config reads and writes the agent's settings.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const DefaultPath = "/etc/servwatch/config.json"

type Config struct {
	Apps []App `json:"apps"`
	Logs []Log `json:"logs"`
	// A log becomes a problem when it has at least this many errors in an hour.
	ErrorsPerHourWarning int `json:"errors_per_hour_warning"`
}

type App struct {
	Name            string `json:"name"`
	Path            string `json:"path"`
	ExpectedWorkers int    `json:"expected_workers"`
	DatabaseURL     string `json:"database_url,omitempty"`
}

type Log struct {
	Name string `json:"name"`
	Path string `json:"path"`
	// ReadFrom is where the service finds the file when it may not go to Path itself.
	ReadFrom string `json:"read_from,omitempty"`
}

func Load(path string) (Config, error) {
	settings := Config{ErrorsPerHourWarning: 10}

	content, err := os.ReadFile(path)
	if err != nil {
		return settings, err
	}

	if err := json.Unmarshal(content, &settings); err != nil {
		return settings, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	return settings, nil
}

// Save keeps the file private, because it can hold a database password.
func Save(path string, settings Config) error {
	content, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, append(content, '\n'), 0o640); err != nil {
		return err
	}
	return os.Chmod(path, 0o640)
}
