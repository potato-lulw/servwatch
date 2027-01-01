package setup

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"servwatch/internal/config"
)

const (
	serviceUser = "servwatch" // created when the package is installed
	// systemd adds this file to the service file that comes with the package.
	extraServiceSettings = "/etc/systemd/system/servwatch.service.d/setup.conf"
)

func apply(chosen choices) error {
	if err := saveSettings(chosen.settings); err != nil {
		return err
	}
	if err := saveServiceSettings(chosen); err != nil {
		return err
	}

	for _, group := range chosen.groupsToJoin {
		if err := runCommand("usermod", "--append", "--groups", group, serviceUser); err != nil {
			return err
		}
	}
	for _, reader := range chosen.reportReaders {
		if err := runCommand("usermod", "--append", "--groups", serviceUser, reader); err != nil {
			return err
		}
	}

	if err := runCommand("systemctl", "daemon-reload"); err != nil {
		return err
	}
	if err := runCommand("systemctl", "enable", "servwatch"); err != nil {
		return err
	}
	return runCommand("systemctl", "restart", "servwatch")
}

// saveSettings lets only root change the settings and only the service read them.
func saveSettings(settings config.Config) error {
	if err := config.Save(config.DefaultPath, settings); err != nil {
		return err
	}

	group, err := user.LookupGroup(serviceUser)
	if err != nil {
		return err
	}
	groupID, err := strconv.Atoi(group.Gid)
	if err != nil {
		return err
	}
	return os.Chown(config.DefaultPath, 0, groupID)
}

func saveServiceSettings(chosen choices) error {
	lines := []string{"# Written by `servwatch setup`.", "[Service]"}

	if chosen.seePrograms {
		lines = append(lines,
			"# Needed to see which program owns each port.",
			"AmbientCapabilities=CAP_SYS_PTRACE CAP_DAC_READ_SEARCH",
			"CapabilityBoundingSet=CAP_SYS_PTRACE CAP_DAC_READ_SEARCH",
		)
	}
	if len(chosen.sharedFolders) > 0 {
		lines = append(lines, "# Log folders the service can see without being able to enter the folders above them.")
	}
	for _, folder := range chosen.sharedFolders {
		// The dash lets the service start even if the folder is gone.
		lines = append(lines, fmt.Sprintf("BindReadOnlyPaths=-%s:%s", folder.source, folder.target))
	}
	if usesRemoteDatabase(chosen.settings) {
		lines = append(lines,
			"# Needed to reach a database on another machine.",
			"IPAddressDeny=",
		)
	}

	if err := os.MkdirAll(filepath.Dir(extraServiceSettings), 0o755); err != nil {
		return err
	}
	content := strings.Join(lines, "\n") + "\n"
	return os.WriteFile(extraServiceSettings, []byte(content), 0o644)
}

// serviceCanRead tries to open the file as the service user, as if it had joined the groups.
func serviceCanRead(path string, extraGroups []string) bool {
	groups := strings.Join(append([]string{serviceUser}, extraGroups...), ",")
	command := exec.Command("setpriv",
		"--reuid", serviceUser, "--regid", serviceUser, "--groups", groups,
		"test", "-r", path)
	return command.Run() == nil
}

func groupOf(path string) (string, error) {
	details, err := os.Stat(path)
	if err != nil {
		return "", err
	}

	groupID := details.Sys().(*syscall.Stat_t).Gid
	group, err := user.LookupGroupId(strconv.Itoa(int(groupID)))
	if err != nil {
		return "", err
	}
	return group.Name, nil
}

func runCommand(name string, arguments ...string) error {
	output, err := exec.Command(name, arguments...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s failed: %w\n%s", name, err, output)
	}
	return nil
}
