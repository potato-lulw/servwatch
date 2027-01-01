package dashboard

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"servwatch/internal/desktop"
)

func TestOnlyRequestsWithTheKeyAreAnswered(t *testing.T) {
	monitor, err := desktop.NewMonitor(filepath.Join(t.TempDir(), "servers.json"))
	if err != nil {
		t.Fatal(err)
	}
	dashboard, err := Start(monitor)
	if err != nil {
		t.Fatal(err)
	}
	address, _, _ := strings.Cut(dashboard.URL(""), "/#")
	token := dashboard.token

	status := func(path, key, host string) int {
		request, _ := http.NewRequest("GET", address+path, nil)
		request.Header.Set(tokenHeader, key)
		if host != "" {
			request.Host = host
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		return response.StatusCode
	}

	if code := status("/api/state", token, ""); code != http.StatusOK {
		t.Errorf("with the key: %d", code)
	}
	if code := status("/api/state", "wrong", ""); code != http.StatusForbidden {
		t.Errorf("with a wrong key: %d", code)
	}
	if code := status("/api/state", token, "evil.example"); code != http.StatusForbidden {
		t.Errorf("through another name: %d", code)
	}
}
