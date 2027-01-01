// Package setup asks what to watch, then starts the service.
package setup

import (
	"bufio"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"servwatch/internal/collect"
	"servwatch/internal/config"
)

const nginxErrorLog = "/var/log/nginx/error.log"

// choices holds every answer. Nothing is changed until the user confirms them.
type choices struct {
	settings      config.Config
	seePrograms   bool
	groupsToJoin  []string
	sharedFolders []sharedFolder
	reportReaders []string
}

func Run() error {
	if os.Geteuid() != 0 {
		return errors.New("setup needs root, run `sudo servwatch setup`")
	}

	questions := prompt{input: bufio.NewReader(os.Stdin)}

	if fileExists(config.DefaultPath) {
		replace, err := questions.askYesOrNo("servwatch is already set up. Replace its settings?", false)
		if err != nil || !replace {
			return err
		}
	}

	chosen, err := askEverything(questions)
	if err != nil {
		return err
	}

	showSummary(chosen)
	confirmed, err := questions.askYesOrNo("Save this and start the service?", true)
	if err != nil {
		return err
	}
	if !confirmed {
		fmt.Println("Nothing was changed.")
		return nil
	}

	if err := apply(chosen); err != nil {
		return err
	}
	fmt.Println("\nservwatch is running. Use `sudo servwatch show` to see what it collects.")
	return nil
}

func askEverything(questions prompt) (choices, error) {
	chosen := choices{settings: config.Config{ErrorsPerHourWarning: 10}}
	var err error

	chosen.settings.Apps, err = askApps(questions)
	if err != nil {
		return chosen, err
	}

	chosen.settings.Logs, err = askLogs(questions, chosen.settings.Apps)
	if err != nil {
		return chosen, err
	}

	if err := askLogAccess(questions, &chosen); err != nil {
		return chosen, err
	}

	fmt.Println("\nTo show which program owns each port, and which app each worker belongs to,")
	fmt.Println("the service needs two extra Linux permissions. They would also let it read any")
	fmt.Println("file on this server. Without them you still see ports, without program names.")
	chosen.seePrograms, err = questions.askYesOrNo("Allow this?", false)
	if err != nil {
		return chosen, err
	}

	fmt.Println()
	reader, err := questions.ask("Which user do you SSH in as? They will be able to read the report", os.Getenv("SUDO_USER"))
	if err != nil {
		return chosen, err
	}
	if reader != "" && reader != "root" {
		chosen.reportReaders = []string{reader}
	}
	return chosen, nil
}

func askApps(questions prompt) ([]config.App, error) {
	var apps []config.App

	for {
		fmt.Println()
		path, err := questions.ask("Folder of an app to watch (press Enter when done)", "")
		if err != nil {
			return nil, err
		}
		if path == "" {
			return apps, nil
		}
		if !filepath.IsAbs(path) || !fileExists(path) {
			fmt.Println("  That folder does not exist. Type the full path, such as /srv/shop.")
			continue
		}

		app, err := askApp(questions, filepath.Clean(path), apps)
		if err != nil {
			return nil, err
		}
		apps = append(apps, app)
	}
}

func askApp(questions prompt, path string, otherApps []config.App) (config.App, error) {
	app := config.App{Path: path}
	var err error

	suggestedName := filepath.Base(path)
	if suggestedName == "current" {
		suggestedName = filepath.Base(filepath.Dir(path))
	}
	app.Name, err = questions.ask("  Name", suggestedName)
	if err != nil {
		return app, err
	}

	runningWorkers, err := collect.CountRunningWorkers(app, append(slices.Clone(otherApps), app))
	if err != nil {
		return app, err
	}
	app.ExpectedWorkers, err = questions.askNumber("  How many delayed_job workers should be running?", runningWorkers)
	if err != nil {
		return app, err
	}

	fmt.Println("  To count failed jobs, give a database login that can only read, like")
	fmt.Println("  postgres://reader:password@localhost/shop_production (not shown as you type)")
	for {
		app.DatabaseURL, err = questions.askSecret("  Database address (press Enter to skip)")
		if err != nil || app.DatabaseURL == "" || isPostgresAddress(app.DatabaseURL) {
			return app, err
		}
		fmt.Println("  It should start with postgres://")
	}
}

func askLogs(questions prompt, apps []config.App) ([]config.Log, error) {
	var logs []config.Log
	fmt.Println()

	for _, app := range apps {
		path := filepath.Join(app.Path, "log/production.log")
		if !fileExists(path) {
			continue
		}

		watch, err := questions.askYesOrNo("Count errors in "+path+"?", true)
		if err != nil {
			return nil, err
		}
		if watch {
			logs = append(logs, config.Log{Name: app.Name, Path: path})
		}
	}

	if fileExists(nginxErrorLog) {
		watch, err := questions.askYesOrNo("Count errors in "+nginxErrorLog+"?", true)
		if err != nil {
			return nil, err
		}
		if watch {
			logs = append(logs, config.Log{Name: "nginx", Path: nginxErrorLog})
		}
	}

	for {
		path, err := questions.ask("Another log file to watch (press Enter when done)", "")
		if err != nil {
			return nil, err
		}
		if path == "" {
			return logs, nil
		}
		if !filepath.IsAbs(path) || !fileExists(path) {
			fmt.Println("  That file does not exist. Type the full path.")
			continue
		}

		name := strings.TrimSuffix(filepath.Base(path), ".log")
		logs = append(logs, config.Log{Name: name, Path: path})
	}
}

func showSummary(chosen choices) {
	fmt.Println("\nservwatch will watch:")
	for _, app := range chosen.settings.Apps {
		jobs := "failed jobs not counted"
		if app.DatabaseURL != "" {
			jobs = "failed jobs counted"
		}
		fmt.Printf("  app %s in %s, %d workers expected, %s\n", app.Name, app.Path, app.ExpectedWorkers, jobs)
	}
	for _, log := range chosen.settings.Logs {
		fmt.Printf("  log %s\n", log.Path)
	}
	fmt.Println("  CPU, memory, disk, ports and the last restart")

	for _, folder := range chosen.sharedFolders {
		fmt.Printf("It can see the folder %s, read-only.\n", folder.source)
	}

	if chosen.seePrograms {
		fmt.Println("It may look into all programs and files, to name the owner of each port.")
	}
	if len(chosen.groupsToJoin) > 0 {
		fmt.Printf("It joins these groups: %s\n", strings.Join(chosen.groupsToJoin, ", "))
	}
	if len(chosen.reportReaders) > 0 {
		fmt.Printf("This user can read the report: %s\n", strings.Join(chosen.reportReaders, ", "))
	}
	if usesRemoteDatabase(chosen.settings) {
		fmt.Println("It may use the network, because a database is on another machine.")
	} else {
		fmt.Println("systemd blocks it from connecting to any other machine.")
	}
	fmt.Println()
}

func isPostgresAddress(address string) bool {
	parsed, err := url.Parse(address)
	return err == nil && (parsed.Scheme == "postgres" || parsed.Scheme == "postgresql")
}

func usesRemoteDatabase(settings config.Config) bool {
	localHosts := []string{"", "localhost", "127.0.0.1", "::1"}

	return slices.ContainsFunc(settings.Apps, func(app config.App) bool {
		parsed, err := url.Parse(app.DatabaseURL)
		return err == nil && !slices.Contains(localHosts, parsed.Hostname())
	})
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
