package dashboard

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const longestClose = 3 * time.Second

// closeOpenWindow closes the window that is already open, so there is only ever one.
// The new window then also appears in front, which an old one can't do on Wayland.
func closeOpenWindow(profile string) error {
	pid, isOpen := browserUsing(profile)
	if !isOpen {
		return nil
	}

	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		return err
	}

	deadline := time.Now().Add(longestClose)
	for time.Now().Before(deadline) {
		if _, isOpen := browserUsing(profile); !isOpen {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.New("the open window did not close")
}

// browserUsing finds the browser that has our profile open. Chrome keeps a link
// named SingletonLock in the profile, which points to <computer name>-<process number>.
func browserUsing(profile string) (int, bool) {
	target, err := os.Readlink(filepath.Join(profile, "SingletonLock"))
	if err != nil {
		return 0, false
	}

	pidText := target[strings.LastIndex(target, "-")+1:]
	pid, err := strconv.Atoi(pidText)
	if err != nil {
		return 0, false
	}

	// After a crash the link stays, and another program can get the same number.
	commandLine, err := os.ReadFile(filepath.Join("/proc", pidText, "cmdline"))
	if err != nil {
		return 0, false
	}
	isOurs := strings.Contains(string(commandLine), "--user-data-dir="+profile)
	return pid, isOurs
}
