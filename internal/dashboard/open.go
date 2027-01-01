package dashboard

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Open shows the dashboard. Chrome can show it like an app, without tabs or an address bar.
func (dashboard *Dashboard) Open() error {
	for _, browser := range []string{"google-chrome", "chromium", "chromium-browser", "brave-browser"} {
		path, err := exec.LookPath(browser)
		if err != nil {
			continue
		}
		return start(path, "--app="+dashboard.privateAddress(), "--window-size=1080,760")
	}
	return start("xdg-open", dashboard.URL())
}

// privateAddress keeps the key out of the process list, which other users can read.
// It writes a file only you can open, that sends the browser on to the dashboard.
func (dashboard *Dashboard) privateAddress() string {
	folder := os.Getenv("XDG_RUNTIME_DIR")
	if folder == "" {
		return dashboard.URL()
	}

	path := filepath.Join(folder, "servwatch-open.html")
	page := fmt.Sprintf(`<meta http-equiv="refresh" content="0; url=%s">`, dashboard.URL())
	if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
		return dashboard.URL()
	}
	return "file://" + path
}

func start(name string, arguments ...string) error {
	command := exec.Command(name, arguments...)
	if err := command.Start(); err != nil {
		return err
	}

	// Waiting in the background cleans up the process once it ends.
	go command.Wait()
	return nil
}
