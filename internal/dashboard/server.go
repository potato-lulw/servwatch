// Package dashboard serves the window that shows your servers.
// It listens only on this computer, and asks for a secret key made at each start.
package dashboard

import (
	"crypto/rand"
	"embed"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"servwatch/internal/desktop"
	"servwatch/internal/report"
)

//go:embed web
var webFiles embed.FS

const (
	tokenHeader = "X-Servwatch-Token"
	// notInstalled is what the server's shell answers when there is no servwatch.
	notInstalled = "command not found"
)

type Dashboard struct {
	monitor *desktop.Monitor
	address string
	token   string
}

// Start begins serving on a free port that only this computer can reach.
func Start(monitor *desktop.Monitor) (*Dashboard, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}

	dashboard := &Dashboard{
		monitor: monitor,
		address: listener.Addr().String(),
		token:   rand.Text(),
	}

	pages, err := fs.Sub(webFiles, "web")
	if err != nil {
		return nil, err
	}

	routes := http.NewServeMux()
	routes.Handle("GET /", http.FileServerFS(pages))
	routes.HandleFunc("GET /api/state", dashboard.withToken(dashboard.showState))
	routes.HandleFunc("POST /api/check", dashboard.withToken(dashboard.checkNow))
	routes.HandleFunc("POST /api/servers", dashboard.withToken(dashboard.addServer))
	routes.HandleFunc("DELETE /api/servers", dashboard.withToken(dashboard.removeServer))

	go http.Serve(listener, dashboard.onlyThisAddress(routes))
	return dashboard, nil
}

// URL holds the key after the #, which browsers never send over the network.
func (dashboard *Dashboard) URL() string {
	return "http://" + dashboard.address + "/#" + dashboard.token
}

// onlyThisAddress stops a website from reaching us through a name that points here.
func (dashboard *Dashboard) onlyThisAddress(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Host != dashboard.address {
			http.Error(response, "forbidden", http.StatusForbidden)
			return
		}
		response.Header().Set("Content-Security-Policy", "default-src 'self'")
		next.ServeHTTP(response, request)
	})
}

func (dashboard *Dashboard) withToken(next http.HandlerFunc) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		if request.Header.Get(tokenHeader) != dashboard.token {
			http.Error(response, "forbidden", http.StatusForbidden)
			return
		}
		next(response, request)
	}
}

type state struct {
	Servers        []serverState `json:"servers"`
	CheckedAt      *time.Time    `json:"checked_at"`
	Checking       bool          `json:"checking"`
	SuggestedHosts []string      `json:"suggested_hosts"`
}

type serverState struct {
	Name  string `json:"name"`
	Host  string `json:"host"`
	Level string `json:"level"` // checking, ok, warning or critical
	Error string `json:"error,omitempty"`
	// NeedsInstall is true when we can log in, but servwatch is not on the server.
	NeedsInstall bool             `json:"needs_install"`
	Report       *report.Report   `json:"report,omitempty"`
	History      []desktop.Sample `json:"history"`
}

var levels = map[desktop.Color]string{
	desktop.Gray:   "checking",
	desktop.Green:  "ok",
	desktop.Yellow: "warning",
	desktop.Red:    "critical",
}

func (dashboard *Dashboard) showState(response http.ResponseWriter, request *http.Request) {
	current := state{Servers: []serverState{}}
	var addedHosts []string

	for _, status := range dashboard.monitor.Statuses() {
		server := serverState{
			Name:    status.Server.Name,
			Host:    status.Server.Host,
			Level:   levels[status.Color()],
			History: dashboard.monitor.History(status.Server.Name),
		}
		if status.Err != nil {
			server.Error = explain(status.Err.Error())
			server.NeedsInstall = strings.Contains(status.Err.Error(), notInstalled)
		} else if !status.Report.CollectedAt.IsZero() {
			server.Report = &status.Report
		}
		current.Servers = append(current.Servers, server)
		addedHosts = append(addedHosts, status.Server.Host)
	}

	checkedAt, checking := dashboard.monitor.Progress()
	current.Checking = checking
	if !checkedAt.IsZero() {
		current.CheckedAt = &checkedAt
	}
	current.SuggestedHosts = sshHosts(addedHosts)

	response.Header().Set("Content-Type", "application/json")
	json.NewEncoder(response).Encode(current)
}

// explain turns the most common ssh failures into a next step.
func explain(message string) string {
	switch {
	case strings.Contains(message, notInstalled):
		return "servwatch is not installed on this server."
	case strings.Contains(message, "Permission denied"):
		return "SSH refused the login. This needs a key, not a password."
	case strings.Contains(message, "Host key verification failed"):
		return "Connect once with ssh in a terminal, to confirm this is your server."
	case strings.Contains(message, "Could not resolve hostname"):
		return "There is no server with this name. Check ~/.ssh/config."
	}
	return message
}

// sshHosts reads the names in ~/.ssh/config, to suggest them when adding a server.
func sshHosts(alreadyAdded []string) []string {
	hosts := []string{}

	home, err := os.UserHomeDir()
	if err != nil {
		return hosts
	}
	content, err := os.ReadFile(filepath.Join(home, ".ssh", "config"))
	if err != nil {
		return hosts
	}

	for _, line := range strings.Split(string(content), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.EqualFold(fields[0], "Host") {
			continue
		}

		for _, name := range fields[1:] {
			isPattern := strings.ContainsAny(name, "*?!")
			if !isPattern && !slices.Contains(alreadyAdded, name) {
				hosts = append(hosts, name)
			}
		}
	}
	return hosts
}

func (dashboard *Dashboard) checkNow(response http.ResponseWriter, request *http.Request) {
	dashboard.monitor.CheckNow()
}

func (dashboard *Dashboard) addServer(response http.ResponseWriter, request *http.Request) {
	var wanted struct {
		Name string `json:"name"`
		Host string `json:"host"`
	}
	if err := json.NewDecoder(request.Body).Decode(&wanted); err != nil {
		http.Error(response, "the request was not valid", http.StatusBadRequest)
		return
	}

	server := desktop.Server{
		Name: strings.TrimSpace(wanted.Name),
		Host: strings.TrimSpace(wanted.Host),
	}
	if err := dashboard.monitor.Add(server); err != nil {
		http.Error(response, err.Error(), http.StatusBadRequest)
	}
}

func (dashboard *Dashboard) removeServer(response http.ResponseWriter, request *http.Request) {
	name := request.URL.Query().Get("name")
	if err := dashboard.monitor.Remove(name); err != nil {
		http.Error(response, err.Error(), http.StatusInternalServerError)
	}
}
