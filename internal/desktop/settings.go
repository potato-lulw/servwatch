// Package desktop holds everything the top bar app does, apart from drawing the menu.
package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Settings struct {
	CheckEverySeconds int      `json:"check_every_seconds"`
	Servers           []Server `json:"servers"`
}

// A server has either a Host, which is read over SSH, or a ReportFile on this computer.
type Server struct {
	Name       string `json:"name"`
	Host       string `json:"host,omitempty"` // a name from ~/.ssh/config, or user@address
	ReportFile string `json:"report_file,omitempty"`
}

func SettingsPath() (string, error) {
	folder, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(folder, "servwatch", "servers.json"), nil
}

// LoadSettings creates an empty settings file the first time.
func LoadSettings(path string) (Settings, error) {
	settings := Settings{CheckEverySeconds: 60, Servers: []Server{}}

	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings, saveSettings(path, settings)
	}
	if err != nil {
		return settings, err
	}

	if err := json.Unmarshal(content, &settings); err != nil {
		return settings, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	if settings.CheckEverySeconds < 10 {
		settings.CheckEverySeconds = 10
	}

	for _, server := range settings.Servers {
		if err := server.check(); err != nil {
			return settings, err
		}
	}
	return settings, nil
}

func (server Server) check() error {
	// A host starting with a dash would be read by ssh as an option.
	if strings.HasPrefix(server.Host, "-") || strings.ContainsAny(server.Host, " \t\n") {
		return fmt.Errorf("%q is not a valid host", server.Host)
	}
	if server.Name == "" || (server.Host == "") == (server.ReportFile == "") {
		return errors.New("each server needs a name, and either a host or a report_file")
	}
	return nil
}

func saveSettings(path string, settings Settings) error {
	content, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, append(content, '\n'), 0o600)
}
