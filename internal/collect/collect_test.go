package collect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"servwatch/internal/config"
	"servwatch/internal/report"
)

func TestIsWorker(t *testing.T) {
	examples := map[string]bool{
		"delayed_job.0":                            true,
		"delayed_job":                              true,
		"delayed_job_monitor":                      false,
		"ruby bin/delayed_job run":                 true,
		"/usr/bin/ruby3.0 /srv/bin/rake jobs:work": true,
		"ruby bin/delayed_job stop":                false,
		"ruby bin/delayed_job -n 4 restart":        false,
		"tail -f log/delayed_job.log":              false,
		"vim bin/delayed_job":                      false,
		"puma 5.6.5 (tcp://0.0.0.0:3000) [shop]":   false,
	}

	for commandLine, expected := range examples {
		running := process{arguments: parseCommandLine(commandLine)}
		if isWorker(running) != expected {
			t.Errorf("isWorker(%q) should be %v", commandLine, expected)
		}
	}
}

func TestCountWorkersPerApp(t *testing.T) {
	apps := []config.App{
		{Name: "shop", Path: "/srv/shop/current", ExpectedWorkers: 2},
		{Name: "shop-admin", Path: "/srv/shop-admin", ExpectedWorkers: 1},
	}
	worker := []string{"delayed_job.0"}
	processes := []process{
		{pid: 1, arguments: worker, folder: "/srv/shop/releases/20261201"},
		{pid: 2, arguments: worker, folder: "/srv/shop/releases/20261230"},
		{pid: 3, arguments: worker, folder: "/srv/shop-admin"},
	}

	if running := countWorkers(apps[0], apps, processes).Running; running != 2 {
		t.Errorf("shop should have 2 workers, got %d", running)
	}
	if running := countWorkers(apps[1], apps, processes).Running; running != 1 {
		t.Errorf("shop-admin should have 1 worker, got %d", running)
	}
}

func TestCountWorkersSaysWhenItCannotKnow(t *testing.T) {
	apps := []config.App{
		{Name: "shop", Path: "/srv/shop", ExpectedWorkers: 1},
		{Name: "admin", Path: "/srv/admin", ExpectedWorkers: 1},
	}
	hidden := []process{{pid: 1, arguments: []string{"delayed_job"}}}

	if countWorkers(apps[0], apps, hidden).Error == "" {
		t.Error("a hidden worker should give an error, not a count of zero")
	}

	onlyApp := apps[:1]
	if workers := countWorkers(onlyApp[0], onlyApp, hidden); workers.Running != 1 || workers.Error != "" {
		t.Errorf("with one app the worker must belong to it, got %+v", workers)
	}
}

func TestParseListeners(t *testing.T) {
	content := `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:1538 00000000:0000 0A 00000000:00000000 00:00000000 00000000   113        0 111 1
   1: 00000000:0BB8 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 222 1
   2: 0100007F:1538 0100007F:9999 01 00000000:00000000 00:00000000 00000000  1000        0 333 1
   3: 00000000000000000000000001000000:0050 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 444 1`

	expected := []listener{
		{port: 5432, public: false, socket: "111"},
		{port: 3000, public: true, socket: "222"},
		{port: 80, public: false, socket: "444"},
	}

	listeners := parseListeners(content)
	if len(listeners) != len(expected) {
		t.Fatalf("got %+v", listeners)
	}
	for index := range expected {
		if listeners[index] != expected[index] {
			t.Errorf("got %+v, expected %+v", listeners[index], expected[index])
		}
	}
}

func TestParseProcessStat(t *testing.T) {
	stat := "42 (odd) name) S 1 42 42 0 -1 4194560 0 0 0 0 0 0 0 0 20 0 1 0 6000 0 0"
	bootedAt := time.Unix(1000, 0)

	name, startedAt := parseProcessStat(stat, bootedAt)
	if name != "odd) name" {
		t.Errorf("wrong name %q", name)
	}
	if !startedAt.Equal(time.Unix(1060, 0)) {
		t.Errorf("wrong start time %v", startedAt)
	}
}

func TestParseErrorLine(t *testing.T) {
	prefix := "F, [2026-12-30T10:22:16.123456 #123] FATAL -- : [0b3c9a52-7a5e-4d36-9d6e-2f0f5a0c9d11] "
	examples := map[string]string{
		prefix + "ActiveRecord::RecordNotFound (Couldn't find Order with 'id'=981):": "ActiveRecord::RecordNotFound (Couldn'…'id'…'",
		prefix: "",
		prefix + "app/models/order.rb:12:in `find_order'":                                            "",
		prefix + "    12:   render :show":                                                            "",
		"I, [2026-12-30T10:22:16.123456 #123]  INFO -- : Completed 200 OK":                           "",
		"E, [2026-12-30T10:22:16.1 #1] ERROR -- : Sync failed for someone@example.com after 30s":     "Sync failed for <email> after Ns",
		`2026/12/30 10:22:16 [error] 12#12: *45 connect() failed (111: Connection refused) "GET /x"`: "connect() failed (N: Connection refused) '…'",
		"2026-12-30 ERROR: disk write failed":                                                        "disk write failed",
	}

	for line, expected := range examples {
		message, isError := parseErrorLine(line)
		if strings.HasPrefix(expected, "ActiveRecord") {
			if !isError || !strings.HasPrefix(message, "ActiveRecord::RecordNotFound") || strings.Contains(message, "981") {
				t.Errorf("got %q", message)
			}
			continue
		}
		if message != expected || isError != (expected != "") {
			t.Errorf("%q gave %q, expected %q", line, message, expected)
		}
	}
}

func TestLogFollowerCountsOnlyNewLinesAndSurvivesRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	start := time.Now()
	writeFile(t, path, "ERROR: old\n")
	follower := newLogFollower(config.Log{Name: "app", Path: path})

	expectErrors := func(step string, now time.Time, expected int) {
		t.Helper()
		result := follower.read(now)
		if result.ErrorsLastHour != expected || result.Error != "" {
			t.Errorf("%s: expected %d errors, got %+v", step, expected, result)
		}
	}

	expectErrors("old lines", start, 0)

	appendFile(t, path, "ERROR: new\nERROR: unfinis")
	expectErrors("unfinished line", start, 1)

	appendFile(t, path, "hed\n")
	expectErrors("finished line", start, 2)

	os.Rename(path, path+".1")
	writeFile(t, path, "ERROR: after rotation\n")
	expectErrors("rotated log", start.Add(time.Minute), 3)

	expectErrors("an hour later", start.Add(61*time.Minute), 0)
}

func TestLogFollowerReportsMissingPermission(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read everything")
	}
	path := filepath.Join(t.TempDir(), "app.log")
	writeFile(t, path, "")
	os.Chmod(path, 0)

	result := newLogFollower(config.Log{Path: path}).read(time.Now())
	if result.Error != "no permission to read this log" {
		t.Errorf("got %q", result.Error)
	}
}

func TestFindProblems(t *testing.T) {
	healthy := report.Report{Health: report.Health{DiskPercent: 50, CPUCount: 2}}
	if problems := findProblems(healthy, 10); len(problems) != 0 {
		t.Errorf("expected no problems, got %+v", problems)
	}

	unhealthy := report.Report{
		Health: report.Health{DiskPercent: 96, CPUCount: 2},
		Apps: []report.App{
			{Name: "shop", Workers: report.Workers{Running: 2, Expected: 4}, Jobs: &report.Jobs{FailedLastHour: 3}},
			{Name: "admin", Workers: report.Workers{Running: 0, Expected: 1}},
		},
		Logs: []report.Log{{Name: "nginx", ErrorsLastHour: 10}},
	}
	expected := []string{
		"critical disk is 96% full",
		"warning shop: 2 of 4 workers running",
		"warning shop: 3 jobs failed in the last hour",
		"critical admin: 0 of 1 workers running",
		"warning nginx log: 10 errors in the last hour",
	}

	var found []string
	for _, problem := range findProblems(unhealthy, 10) {
		found = append(found, string(problem.Level)+" "+problem.Message)
	}
	if strings.Join(found, "\n") != strings.Join(expected, "\n") {
		t.Errorf("got:\n%s", strings.Join(found, "\n"))
	}
}

func TestInvalidDatabaseAddressDoesNotLeakPassword(t *testing.T) {
	jobs := readJobs("postgres://reader:hunter2@local host:bad/shop")
	if jobs.Error == "" || strings.Contains(jobs.Error, "hunter2") {
		t.Errorf("got %q", jobs.Error)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func appendFile(t *testing.T, path, content string) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	if _, err := file.WriteString(content); err != nil {
		t.Fatal(err)
	}
}
