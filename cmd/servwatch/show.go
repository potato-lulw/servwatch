package main

import (
	"fmt"
	"time"

	"servwatch/internal/report"
)

func show(reportPath string) error {
	latest, err := loadFreshReport(reportPath)
	if err != nil {
		return err
	}

	fmt.Printf("%s, collected at %s\n", latest.Hostname, formatTime(latest.CollectedAt))
	showProblems(latest.Problems)
	showHealth(latest)
	showApps(latest.Apps)
	showPorts(latest.Ports)
	showLogs(latest.Logs)
	return nil
}

func showProblems(problems []report.Problem) {
	fmt.Println("\nProblems")
	if len(problems) == 0 {
		fmt.Println("  none")
	}
	for _, problem := range problems {
		fmt.Printf("  %s: %s\n", problem.Level, problem.Message)
	}
}

func showHealth(latest report.Report) {
	health := latest.Health
	fmt.Println("\nServer (from /proc/stat, /proc/meminfo, /proc/loadavg and the disk at /)")
	fmt.Printf("  last restart  %s\n", formatTime(latest.BootedAt))
	fmt.Printf("  CPU           %.0f%% (load %.1f on %d CPUs)\n", health.CPUPercent, health.LoadAverage, health.CPUCount)
	fmt.Printf("  memory        %.0f%%\n", health.MemoryPercent)
	fmt.Printf("  disk          %.0f%%\n", health.DiskPercent)
}

func showApps(apps []report.App) {
	fmt.Println("\nApps (workers from the process list, jobs from the delayed_jobs table)")
	for _, app := range apps {
		fmt.Printf("  %s\n", app.Name)

		if app.Workers.Error != "" {
			fmt.Printf("    workers  unknown, %s\n", app.Workers.Error)
		} else {
			fmt.Printf("    workers  %d running, %d expected\n", app.Workers.Running, app.Workers.Expected)
		}

		if app.Jobs == nil {
			fmt.Println("    jobs     not set up")
		} else if app.Jobs.Error != "" {
			fmt.Printf("    jobs     unknown, %s\n", app.Jobs.Error)
		} else {
			fmt.Printf("    jobs     %d failed (%d in the last hour), %d waiting\n",
				app.Jobs.Failed, app.Jobs.FailedLastHour, app.Jobs.Waiting)
		}
	}
}

func showPorts(ports []report.Port) {
	fmt.Println("\nPorts (from /proc/net/tcp)")
	for _, port := range ports {
		reach := "this server only"
		if port.Public {
			reach = "open to the network"
		}

		owner := "no permission to see the program"
		if port.Process != "" {
			owner = fmt.Sprintf("%s, started %s", port.Process, formatTime(*port.StartedAt))
		}
		if port.App != "" {
			owner = port.App + ": " + owner
		}
		fmt.Printf("  %-6d %-20s %s\n", port.Number, reach, owner)
	}
}

func showLogs(logs []report.Log) {
	fmt.Println("\nLogs")
	if len(logs) == 0 {
		fmt.Println("  none chosen")
	}
	for _, log := range logs {
		if log.Error != "" {
			fmt.Printf("  %s (%s): %s\n", log.Name, log.Path, log.Error)
			continue
		}

		fmt.Printf("  %s (%s): %d errors in the last hour, watching since %s\n",
			log.Name, log.Path, log.ErrorsLastHour, formatTime(log.WatchingSince))
		for _, group := range log.TopErrors {
			fmt.Printf("    %dx %s\n", group.Count, group.Message)
		}
	}
}

func formatTime(moment time.Time) string {
	return moment.Local().Format("2 Jan 2006 15:04")
}
