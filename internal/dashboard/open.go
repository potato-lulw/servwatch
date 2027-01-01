package dashboard

import (
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const doubleClick = 2 * time.Second

// Open shows the dashboard. Chrome can show it like an app, without tabs or an address bar.
func (dashboard *Dashboard) Open(serverName string) error {
	dashboard.opening.Lock()
	defer dashboard.opening.Unlock()

	// The second click of a double click would close the window that is just starting.
	if time.Since(dashboard.openedAt) < doubleClick {
		return nil
	}
	dashboard.openedAt = time.Now()

	address := dashboard.URL(serverName)

	for _, browser := range []string{"google-chrome", "chromium", "chromium-browser", "brave-browser"} {
		path, err := exec.LookPath(browser)
		if err != nil {
			continue
		}

		profile, err := profileFolder()
		if err != nil {
			return err
		}
		if err := closeOpenWindow(profile); err != nil {
			return err
		}
		return start(path,
			"--app="+privateAddress(address),
			// A profile of its own keeps your browser's themes and extensions out of the window.
			"--user-data-dir="+profile,
			"--no-first-run",
			"--no-default-browser-check",
			"--class=servwatch",
			// The window saves no passwords, so it should not ask to unlock your keyring.
			"--password-store=basic",
			// Use Wayland directly when the desktop has it, instead of going through X11.
			"--ozone-platform-hint=auto",
			"--window-size=1080,760",
		)
	}
	return start("xdg-open", address)
}

func profileFolder() (string, error) {
	folder, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(folder, "servwatch", "window"), nil
}

// privateAddress keeps the key out of the process list, which other users can read.
// It writes a file only you can open, that sends the browser on to the dashboard.
func privateAddress(address string) string {
	folder := os.Getenv("XDG_RUNTIME_DIR")
	if folder == "" {
		return address
	}

	path := filepath.Join(folder, "servwatch-open.html")
	page := fmt.Sprintf(`<meta name="color-scheme" content="light dark"><meta http-equiv="refresh" content="0; url=%s">`,
		html.EscapeString(address))
	if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
		return address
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
