package desktop

import (
	"errors"
	"slices"
	"sync"
	"time"

	"servwatch/internal/report"
)

// historyLength keeps about an hour, with one check a minute.
const historyLength = 60

// Sample is one point in the charts.
type Sample struct {
	At     time.Time `json:"at"`
	CPU    float64   `json:"cpu"`
	Memory float64   `json:"memory"`
}

// Monitor keeps the list of servers and checks them again and again.
type Monitor struct {
	settingsPath string
	checkNow     chan struct{}

	// lock guards the fields below, because the window and the menu use them too.
	lock      sync.Mutex
	settings  Settings
	statuses  map[string]Status   // by server name, only for servers checked at least once
	history   map[string][]Sample // by server name, oldest first
	checkedAt time.Time
	checking  bool
}

func NewMonitor(settingsPath string) (*Monitor, error) {
	settings, err := LoadSettings(settingsPath)
	if err != nil {
		return nil, err
	}

	return &Monitor{
		settingsPath: settingsPath,
		checkNow:     make(chan struct{}, 1),
		settings:     settings,
		statuses:     map[string]Status{},
		history:      map[string][]Sample{},
	}, nil
}

// Watch never returns. It calls changed with each thing worth a notification,
// and updated when there is something new to show.
func (monitor *Monitor) Watch(changed func(string), updated func()) {
	for {
		for _, change := range monitor.check() {
			changed(change)
		}
		updated()

		wait := time.Duration(monitor.settings.CheckEverySeconds) * time.Second
		select {
		case <-time.After(wait):
		case <-monitor.checkNow:
		}
	}
}

// check asks every server at the same time, so a slow one does not delay the rest.
func (monitor *Monitor) check() []string {
	monitor.lock.Lock()
	servers := slices.Clone(monitor.settings.Servers)
	monitor.checking = true
	monitor.lock.Unlock()

	latest := make([]Status, len(servers))
	var waiting sync.WaitGroup
	for index, server := range servers {
		waiting.Go(func() {
			fetched, err := Fetch(server)
			latest[index] = Status{Server: server, Report: fetched, Err: err}
		})
	}
	waiting.Wait()

	monitor.lock.Lock()
	defer monitor.lock.Unlock()

	var changes []string
	for _, now := range latest {
		name := now.Server.Name
		if !slices.Contains(monitor.settings.Servers, now.Server) {
			continue // it was removed while we were checking
		}

		// The first check of a server only shows it. Notifications are for changes.
		before, seen := monitor.statuses[name]
		if seen {
			changes = append(changes, Changes(before, now)...)
		}

		monitor.statuses[name] = Remember(before, now)
		if now.Err == nil {
			monitor.addToHistory(name, now.Report)
		}
	}
	monitor.checkedAt = time.Now()
	monitor.checking = false
	return changes
}

func (monitor *Monitor) addToHistory(name string, latest report.Report) {
	samples := monitor.history[name]

	// Checking twice within a minute can return the same report.
	isSameReport := len(samples) > 0 && samples[len(samples)-1].At.Equal(latest.CollectedAt)
	if isSameReport {
		return
	}

	samples = append(samples, Sample{
		At:     latest.CollectedAt,
		CPU:    latest.Health.CPUPercent,
		Memory: latest.Health.MemoryPercent,
	})
	if len(samples) > historyLength {
		samples = samples[len(samples)-historyLength:]
	}
	monitor.history[name] = samples
}

// History returns the recent samples of one server, oldest first.
func (monitor *Monitor) History(name string) []Sample {
	monitor.lock.Lock()
	defer monitor.lock.Unlock()
	return slices.Clone(monitor.history[name])
}

// Statuses lists every server in the order they were added.
// A server not checked yet has an empty report and no error.
func (monitor *Monitor) Statuses() []Status {
	monitor.lock.Lock()
	defer monitor.lock.Unlock()

	statuses := []Status{}
	for _, server := range monitor.settings.Servers {
		status, seen := monitor.statuses[server.Name]
		if !seen {
			status = Status{Server: server}
		}
		statuses = append(statuses, status)
	}
	return statuses
}

// Progress says when the last check ended, and if one is running now.
func (monitor *Monitor) Progress() (checkedAt time.Time, checking bool) {
	monitor.lock.Lock()
	defer monitor.lock.Unlock()
	return monitor.checkedAt, monitor.checking
}

// CheckNow asks for a check without waiting. Asking twice does only one.
func (monitor *Monitor) CheckNow() {
	select {
	case monitor.checkNow <- struct{}{}:
	default:
	}
}

func (monitor *Monitor) Add(server Server) error {
	if err := server.check(); err != nil {
		return err
	}

	monitor.lock.Lock()
	defer monitor.lock.Unlock()

	nameTaken := slices.ContainsFunc(monitor.settings.Servers, func(existing Server) bool {
		return existing.Name == server.Name
	})
	if nameTaken {
		return errors.New("you already have a server with that name")
	}

	settings := monitor.settings
	settings.Servers = append(slices.Clone(settings.Servers), server)
	if err := saveSettings(monitor.settingsPath, settings); err != nil {
		return err
	}

	monitor.settings = settings
	monitor.CheckNow()
	return nil
}

func (monitor *Monitor) Remove(name string) error {
	monitor.lock.Lock()
	defer monitor.lock.Unlock()

	settings := monitor.settings
	settings.Servers = slices.DeleteFunc(slices.Clone(settings.Servers), func(server Server) bool {
		return server.Name == name
	})
	if err := saveSettings(monitor.settingsPath, settings); err != nil {
		return err
	}

	monitor.settings = settings
	delete(monitor.statuses, name)
	delete(monitor.history, name)
	monitor.CheckNow()
	return nil
}
