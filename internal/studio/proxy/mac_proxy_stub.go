//go:build !darwin

package proxy

import "fmt"

// MacProxyManager toggles macOS system HTTP proxy (darwin only).
type MacProxyManager struct{}

// MacProxyStatus reports whether Studio enabled the Mac system proxy.
type MacProxyStatus struct {
	Enabled bool   `json:"enabled"`
	Service string `json:"service,omitempty"`
	Host    string `json:"host,omitempty"`
	Port    int    `json:"port,omitempty"`
}

func (m *MacProxyManager) EnableMacSystemProxy(host string, port int) (MacProxyStatus, error) {
	return MacProxyStatus{}, fmt.Errorf("Mac system proxy is only supported on macOS")
}

func (m *MacProxyManager) DisableMacSystemProxy() error { return nil }

func (m *MacProxyManager) Status(host string, port int) MacProxyStatus {
	return MacProxyStatus{Enabled: false, Host: host, Port: port}
}
