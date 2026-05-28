//go:build darwin

package proxy

import (
	"testing"
)

func TestReadProxyState_WiFi(t *testing.T) {
	enabled, host, port, err := readProxyState("Wi-Fi", "web")
	if err != nil {
		t.Fatalf("readProxyState: %v", err)
	}
	t.Logf("web proxy enabled=%v host=%q port=%d", enabled, host, port)
}

func TestPickNetworkService(t *testing.T) {
	svc, err := pickNetworkService()
	if err != nil {
		t.Fatalf("pickNetworkService: %v", err)
	}
	if svc == "" {
		t.Fatal("expected a network service name")
	}
	t.Logf("picked service: %q", svc)
}
