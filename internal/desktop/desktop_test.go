package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"servwatch/internal/report"
)

func TestChanges(t *testing.T) {
	server := Server{Name: "shop", Host: "shop"}
	bootedAt := time.Now()
	workers := report.Problem{Key: "shop/workers", Level: report.Warning, Message: "shop: 1 of 2 workers running"}

	healthy := Status{Server: server, Report: report.Report{BootedAt: bootedAt}}
	broken := Status{Server: server, Report: report.Report{BootedAt: bootedAt, Problems: []report.Problem{workers}}}
	unreachable := Status{Server: server, Err: errors.New("timed out")}

	expect := func(step string, before, now Status, expected ...string) {
		t.Helper()
		got := strings.Join(Changes(before, now), "\n")
		if got != strings.Join(expected, "\n") {
			t.Errorf("%s: got %q", step, got)
		}
	}

	expect("new problem", healthy, broken, "shop: shop: 1 of 2 workers running")
	expect("same problem", broken, broken)
	expect("lost", broken, unreachable, "shop: can't reach it, timed out")

	remembered := Remember(broken, unreachable)
	expect("back", remembered, broken, "shop: reachable again")

	restarted := Status{Server: server, Report: report.Report{BootedAt: bootedAt.Add(time.Hour)}}
	expect("restart", healthy, restarted, "shop: the server restarted")
}

func TestColors(t *testing.T) {
	warning := report.Report{CollectedAt: time.Now(), Problems: []report.Problem{{Level: report.Warning}}}
	statuses := []Status{{}, {Report: warning}}

	if WorstColor(statuses) != Yellow {
		t.Error("expected yellow")
	}
	statuses = append(statuses, Status{Err: errors.New("down")})
	if WorstColor(statuses) != Red {
		t.Error("expected red")
	}
}

func TestSettingsRefuseAHostThatLooksLikeAnOption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "servers.json")
	os.WriteFile(path, []byte(`{"servers":[{"name":"x","host":"-oProxyCommand=bad"}]}`), 0o600)

	if _, err := LoadSettings(path); err == nil {
		t.Error("expected an error")
	}
}

func TestAddAndRemoveServers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "servers.json")
	monitor, err := NewMonitor(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := monitor.Add(Server{Name: "shop", Host: "shop"}); err != nil {
		t.Fatal(err)
	}
	if monitor.Add(Server{Name: "shop", Host: "other"}) == nil {
		t.Error("two servers must not share a name")
	}
	if monitor.Add(Server{Name: "bad", Host: "-oProxyCommand=bad"}) == nil {
		t.Error("a host that looks like an option must be refused")
	}

	saved, _ := LoadSettings(path)
	if len(saved.Servers) != 1 {
		t.Errorf("expected one saved server, got %+v", saved.Servers)
	}

	if err := monitor.Remove("shop"); err != nil {
		t.Fatal(err)
	}
	if statuses := monitor.Statuses(); len(statuses) != 0 {
		t.Errorf("expected no servers, got %+v", statuses)
	}
}
