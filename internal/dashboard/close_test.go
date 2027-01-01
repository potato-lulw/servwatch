package dashboard

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestOnlyOurOwnBrowserIsClosed(t *testing.T) {
	profile := t.TempDir()
	lock := filepath.Join(profile, "SingletonLock")

	// A program that has nothing to do with our window.
	otherProgram := exec.Command("sleep", "30")
	if err := otherProgram.Start(); err != nil {
		t.Fatal(err)
	}
	defer otherProgram.Process.Kill()

	os.Symlink(fmt.Sprintf("my-laptop-%d", otherProgram.Process.Pid), lock)
	if _, isOpen := browserUsing(profile); isOpen {
		t.Error("another program must not be taken for our window")
	}

	// A stand-in for the browser, started with our profile.
	browser := exec.Command("sh", "-c", "sleep 30; true", "--user-data-dir="+profile)
	if err := browser.Start(); err != nil {
		t.Fatal(err)
	}
	go browser.Wait()

	os.Remove(lock)
	os.Symlink(fmt.Sprintf("my-laptop-%d", browser.Process.Pid), lock)
	if err := closeOpenWindow(profile); err != nil {
		t.Error(err)
	}
	if _, isOpen := browserUsing(profile); isOpen {
		t.Error("our window should be closed")
	}
}
