//go:build darwin

package proxy

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

// MacProxyManager toggles macOS system HTTP proxy (used by iOS Simulator).
type MacProxyManager struct {
	mu sync.Mutex

	active         bool
	service        string
	prevWebEnabled bool
	prevWebHost    string
	prevWebPort    int
	prevSecEnabled bool
	prevSecHost    string
	prevSecPort    int
}

// MacProxyStatus reports whether Studio enabled the Mac system proxy.
type MacProxyStatus struct {
	Enabled bool   `json:"enabled"`
	Service string `json:"service,omitempty"`
	Host    string `json:"host,omitempty"`
	Port    int    `json:"port,omitempty"`
}

// EnableMacSystemProxy routes Mac traffic (and iOS Simulator) through host:port.
func (m *MacProxyManager) EnableMacSystemProxy(host string, port int) (MacProxyStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.active {
		return MacProxyStatus{Enabled: true, Service: m.service, Host: host, Port: port}, nil
	}

	service, err := pickNetworkService()
	if err != nil {
		return MacProxyStatus{}, err
	}

	webEnabled, webHost, webPort, err := readProxyState(service, "web")
	if err != nil {
		return MacProxyStatus{}, err
	}
	secEnabled, secHost, secPort, err := readProxyState(service, "secureweb")
	if err != nil {
		return MacProxyStatus{}, err
	}

	if err := setProxy(service, "web", host, port, true); err != nil {
		return MacProxyStatus{}, err
	}
	if err := setProxy(service, "secureweb", host, port, true); err != nil {
		_ = setProxy(service, "web", webHost, webPort, webEnabled)
		return MacProxyStatus{}, err
	}

	m.active = true
	m.service = service
	m.prevWebEnabled = webEnabled
	m.prevWebHost = webHost
	m.prevWebPort = webPort
	m.prevSecEnabled = secEnabled
	m.prevSecHost = secHost
	m.prevSecPort = secPort

	return MacProxyStatus{Enabled: true, Service: service, Host: host, Port: port}, nil
}

// DisableMacSystemProxy restores the previous macOS proxy settings.
func (m *MacProxyManager) DisableMacSystemProxy() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.active {
		return nil
	}

	service := m.service
	_ = setProxy(service, "web", m.prevWebHost, m.prevWebPort, m.prevWebEnabled)
	_ = setProxy(service, "secureweb", m.prevSecHost, m.prevSecPort, m.prevSecEnabled)

	m.active = false
	m.service = ""
	return nil
}

// Status returns current Mac proxy override state.
func (m *MacProxyManager) Status(host string, port int) MacProxyStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.active {
		return MacProxyStatus{Enabled: false, Host: host, Port: port}
	}
	return MacProxyStatus{Enabled: true, Service: m.service, Host: host, Port: port}
}

func pickNetworkService() (string, error) {
	skip := map[string]bool{
		"MT65xx Preloader":  true,
		"iPhone USB":        true,
		"Urban VPN Desktop": true,
	}

	tryPick := func(candidates []string) (string, bool) {
		preferred := []string{"Wi-Fi", "Ethernet", "USB 10/100/1000 LAN", "Thunderbolt Bridge", "Thunderbolt Ethernet"}
		for _, name := range preferred {
			for _, svc := range candidates {
				if svc == name && !skip[svc] && serviceEnabled(svc) {
					return svc, true
				}
			}
		}
		for _, svc := range candidates {
			if !skip[svc] && serviceEnabled(svc) {
				return svc, true
			}
		}
		return "", false
	}

	if ordered, err := listNetworkServiceOrder(); err == nil {
		if svc, ok := tryPick(ordered); ok {
			return svc, nil
		}
	}

	services, err := listNetworkServices()
	if err != nil {
		return "", err
	}
	if svc, ok := tryPick(services); ok {
		return svc, nil
	}
	return "", fmt.Errorf("no suitable network service found (need Wi‑Fi or Ethernet enabled)")
}

func listNetworkServiceOrder() ([]string, error) {
	out, err := exec.Command("networksetup", "-listnetworkserviceorder").CombinedOutput()
	if err != nil {
		return nil, err
	}
	var services []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "(") {
			continue
		}
		// Format: (1) Wi-Fi
		idx := strings.Index(line, ")")
		if idx < 0 || idx+1 >= len(line) {
			continue
		}
		name := strings.TrimSpace(line[idx+1:])
		if name != "" && !strings.HasPrefix(name, "*") {
			services = append(services, name)
		}
	}
	return services, nil
}

func serviceEnabled(service string) bool {
	out, err := exec.Command("networksetup", "-getnetworkserviceenabled", service).CombinedOutput()
	if err != nil {
		return true // assume enabled if check fails
	}
	return strings.Contains(strings.ToLower(string(out)), "enabled")
}

func listNetworkServices() ([]string, error) {
	out, err := exec.Command("networksetup", "-listallnetworkservices").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("networksetup: %s", strings.TrimSpace(string(out)))
	}
	var services []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "An asterisk") {
			continue
		}
		if strings.HasPrefix(line, "*") {
			continue // disabled
		}
		services = append(services, line)
	}
	return services, nil
}

func readProxyState(service, kind string) (enabled bool, host string, port int, err error) {
	var getInfo string
	switch kind {
	case "web":
		getInfo = "-getwebproxy"
	case "secureweb":
		getInfo = "-getsecurewebproxy"
	default:
		return false, "", 0, fmt.Errorf("unknown proxy kind %q", kind)
	}

	infoOut, err := exec.Command("networksetup", getInfo, service).CombinedOutput()
	if err != nil {
		return false, "", 0, fmt.Errorf("networksetup %s %q: %s", getInfo, service, trimNetworksetupError(infoOut))
	}
	for _, line := range strings.Split(string(infoOut), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "Enabled:"):
			enabled = strings.Contains(strings.ToLower(line), "yes")
		case strings.HasPrefix(line, "Server:"):
			host = strings.TrimSpace(strings.TrimPrefix(line, "Server:"))
		case strings.HasPrefix(line, "Port:"):
			portStr := strings.TrimSpace(strings.TrimPrefix(line, "Port:"))
			port, _ = strconv.Atoi(portStr)
		}
	}
	return enabled, host, port, nil
}

func setProxy(service, kind, host string, port int, enabled bool) error {
	var setInfoFlag, setStateFlag string
	switch kind {
	case "web":
		setInfoFlag = "-setwebproxy"
		setStateFlag = "-setwebproxystate"
	case "secureweb":
		setInfoFlag = "-setsecurewebproxy"
		setStateFlag = "-setsecurewebproxystate"
	default:
		return fmt.Errorf("unknown proxy kind %q", kind)
	}

	if enabled && host != "" && port > 0 {
		out, err := exec.Command(
			"networksetup",
			setInfoFlag, service, host, strconv.Itoa(port), "off", "", "",
		).CombinedOutput()
		if err != nil {
			return fmt.Errorf("networksetup %s %q: %s", setInfoFlag, service, trimNetworksetupError(out))
		}
		if enabled {
			_ = exec.Command(
				"networksetup", "-setproxybypassdomains", service,
				"localhost", "127.0.0.1", "*.local", "192.168.0.0/16", "10.0.0.0/8",
			).Run()
		}
	}

	state := "off"
	if enabled {
		state = "on"
	}
	out, err := exec.Command("networksetup", setStateFlag, service, state).CombinedOutput()
	if err != nil {
		return fmt.Errorf("networksetup %s %q: %s", setStateFlag, service, trimNetworksetupError(out))
	}
	return nil
}

func trimNetworksetupError(out []byte) string {
	s := strings.TrimSpace(string(out))
	if idx := strings.LastIndex(s, "** Error:"); idx >= 0 {
		return strings.TrimSpace(s[idx:])
	}
	// networksetup dumps full help on unknown commands — keep only the tail.
	if len(s) > 400 {
		return s[len(s)-400:]
	}
	return s
}
