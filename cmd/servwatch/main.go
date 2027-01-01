// servwatch runs on a server and reports on its health, ports, workers and logs.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"servwatch/internal/collect"
	"servwatch/internal/config"
	"servwatch/internal/report"
	"servwatch/internal/setup"
)

const (
	defaultReportPath = "/run/servwatch/report.json"
	collectEvery      = time.Minute
	oldestReport      = 3 * time.Minute
)

const help = `servwatch watches this server. It only reads, and it never sends data out by itself.

  servwatch setup    choose what to watch, then start the service
  servwatch show     show everything it collects, in plain text
  servwatch report   print the same data as JSON (the desktop app reads this over SSH)
  servwatch run      run the service (systemd does this for you)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Print(help)
		return
	}

	command := os.Args[1]
	options := flag.NewFlagSet(command, flag.ExitOnError)
	configPath := options.String("config", config.DefaultPath, "settings file")
	reportPath := options.String("report-file", defaultReportPath, "where the latest report is kept")
	options.Parse(os.Args[2:])

	var err error
	switch command {
	case "setup":
		err = setup.Run()
	case "run":
		err = run(*configPath, *reportPath)
	case "show":
		err = show(*reportPath)
	case "report":
		err = printReport(*reportPath)
	case "help", "-h", "--help":
		fmt.Print(help)
	default:
		err = fmt.Errorf("unknown command %q, run `servwatch help`", command)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "servwatch:", err)
		os.Exit(1)
	}
}

func run(configPath, reportPath string) error {
	settings, err := config.Load(configPath)
	if err != nil {
		return err
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	collector := collect.New(settings)
	nextCollection := time.NewTicker(collectEvery)
	defer nextCollection.Stop()

	for {
		current, err := collector.Collect()
		if err == nil {
			err = report.Save(reportPath, current)
		}
		if err != nil {
			log.Println("could not make a report:", err)
		}

		select {
		case <-nextCollection.C:
		case <-stop:
			return nil
		}
	}
}

// loadFreshReport refuses an old report, so a stopped service never looks healthy.
func loadFreshReport(path string) (report.Report, error) {
	latest, err := report.Load(path)
	if errors.Is(err, os.ErrNotExist) {
		return latest, errors.New("the service is not running, run `sudo servwatch setup`")
	}
	if errors.Is(err, os.ErrPermission) {
		return latest, errors.New("this user may not read the report, add it to the servwatch group")
	}
	if err != nil {
		return latest, err
	}

	age := time.Since(latest.CollectedAt)
	if age > oldestReport {
		return latest, fmt.Errorf("the service stopped reporting %s ago", age.Round(time.Minute))
	}
	return latest, nil
}

func printReport(path string) error {
	if _, err := loadFreshReport(path); err != nil {
		return err
	}

	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = io.Copy(os.Stdout, file)
	return err
}
