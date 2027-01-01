package collect

import (
	"encoding/hex"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"servwatch/internal/config"
	"servwatch/internal/report"
)

// listener is a port that is open for connections. The socket number is how
// Linux connects it to the process that opened it.
type listener struct {
	port   int
	public bool
	socket string
}

func readPorts(processes []process, apps []config.App) ([]report.Port, error) {
	var listeners []listener
	for _, path := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		content, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue // IPv6 is turned off
		}
		if err != nil {
			return nil, err
		}
		listeners = append(listeners, parseListeners(string(content))...)
	}

	owners := socketOwners(processes)
	return describePorts(listeners, owners, apps), nil
}

func parseListeners(content string) []listener {
	const addressField, stateField, socketField = 1, 3, 9
	const listening = "0A"

	var listeners []listener
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) <= socketField || fields[stateField] != listening {
			continue
		}

		address, portText, _ := strings.Cut(fields[addressField], ":")
		port, err := strconv.ParseInt(portText, 16, 32)
		if err != nil {
			continue
		}

		listeners = append(listeners, listener{
			port:   int(port),
			public: !parseAddress(address).IsLoopback(),
			socket: fields[socketField],
		})
	}
	return listeners
}

// parseAddress reads the hex address. Each group of 4 bytes is stored backwards.
func parseAddress(text string) net.IP {
	bytes, err := hex.DecodeString(text)
	if err != nil || len(bytes)%4 != 0 {
		return nil
	}

	for start := 0; start < len(bytes); start += 4 {
		group := bytes[start : start+4]
		group[0], group[3] = group[3], group[0]
		group[1], group[2] = group[2], group[1]
	}
	return net.IP(bytes)
}

// socketOwners finds which process has each socket open.
// Processes we are not allowed to look into are left out.
func socketOwners(processes []process) map[string]process {
	owners := map[string]process{}

	for _, running := range processes {
		openFilesFolder := filepath.Join("/proc", strconv.Itoa(running.pid), "fd")
		openFiles, err := os.ReadDir(openFilesFolder)
		if err != nil {
			continue
		}

		for _, openFile := range openFiles {
			target, err := os.Readlink(filepath.Join(openFilesFolder, openFile.Name()))
			if err != nil {
				continue
			}

			// A socket looks like: socket:[12345]
			socket, isSocket := strings.CutPrefix(target, "socket:[")
			if !isSocket {
				continue
			}
			socket = strings.TrimSuffix(socket, "]")

			// Several workers can share a socket. The oldest one opened it.
			known, exists := owners[socket]
			if !exists || running.startedAt.Before(known.startedAt) {
				owners[socket] = running
			}
		}
	}
	return owners
}

// describePorts lists each port once, even if it is open on both IPv4 and IPv6.
func describePorts(listeners []listener, owners map[string]process, apps []config.App) []report.Port {
	portsByNumber := map[int]report.Port{}

	for _, open := range listeners {
		port := portsByNumber[open.port]
		port.Number = open.port
		port.Public = port.Public || open.public

		owner, known := owners[open.socket]
		if known {
			startedAt := owner.startedAt
			port.Process = owner.name
			port.PID = owner.pid
			port.App = appFor(owner, apps)
			port.StartedAt = &startedAt
		}
		portsByNumber[open.port] = port
	}

	ports := []report.Port{}
	for _, port := range portsByNumber {
		ports = append(ports, port)
	}
	sort.Slice(ports, func(first, second int) bool {
		return ports[first].Number < ports[second].Number
	})
	return ports
}
