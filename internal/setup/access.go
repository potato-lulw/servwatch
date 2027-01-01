package setup

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const sharedFoldersRoot = "/run/servwatch-logs"

// sharedFolder is a log folder that systemd shows to the service at another place.
type sharedFolder struct {
	source string
	target string
}

// askLogAccess asks before giving the service any access it does not have yet.
func askLogAccess(questions prompt, chosen *choices) error {
	for index, log := range chosen.settings.Logs {
		if serviceCanRead(log.Path, chosen.groupsToJoin) {
			continue
		}
		fmt.Printf("\nThe service can't read %s yet.\n", log.Path)

		realPath, err := filepath.EvalSymlinks(log.Path)
		if err != nil {
			return err
		}
		details, err := os.Stat(realPath)
		if err != nil {
			return err
		}

		// If everyone may read the file, only the folders above it are in the way.
		everyoneCanRead := details.Mode().Perm()&0o004 != 0
		if everyoneCanRead && canBeShared(filepath.Dir(realPath)) {
			readFrom, err := askToShare(questions, chosen, realPath)
			if err != nil {
				return err
			}
			chosen.settings.Logs[index].ReadFrom = readFrom
			continue
		}

		if err := askToJoinGroup(questions, chosen, log.Path); err != nil {
			return err
		}
	}
	return nil
}

// These characters have a special meaning in a systemd service file.
func canBeShared(folder string) bool {
	return !strings.ContainsAny(folder, " :%\\\"'")
}

// askToShare returns where the service will find the log, or "" if the user says no.
func askToShare(questions prompt, chosen *choices, logPath string) (string, error) {
	source := filepath.Dir(logPath)
	alreadyShared := slices.IndexFunc(chosen.sharedFolders, func(folder sharedFolder) bool {
		return folder.source == source
	})

	if alreadyShared >= 0 {
		return filepath.Join(chosen.sharedFolders[alreadyShared].target, filepath.Base(logPath)), nil
	}

	fmt.Printf("systemd can show it the folder %s, read-only. No permissions change.\n", source)
	fmt.Println("It could then read the files in that folder that everyone on this server may read.")
	share, err := questions.askYesOrNo("Allow this?", true)
	if err != nil || !share {
		return "", err
	}

	target := fmt.Sprintf("%s/%d", sharedFoldersRoot, len(chosen.sharedFolders))
	chosen.sharedFolders = append(chosen.sharedFolders, sharedFolder{source, target})
	return filepath.Join(target, filepath.Base(logPath)), nil
}

// askToJoinGroup asks first, because a group can give access to more than the log.
func askToJoinGroup(questions prompt, chosen *choices, logPath string) error {
	group, err := groupOf(logPath)
	if err != nil {
		return err
	}

	groupsWithThisOne := append(slices.Clone(chosen.groupsToJoin), group)
	if group == "root" || !serviceCanRead(logPath, groupsWithThisOne) {
		fmt.Println("Joining a group would not fix it. The report will say it has no permission.")
		return nil
	}

	question := fmt.Sprintf("Let it join the group %q? It can then read everything that group can", group)
	join, err := questions.askYesOrNo(question, true)
	if join {
		chosen.groupsToJoin = groupsWithThisOne
	}
	return err
}
