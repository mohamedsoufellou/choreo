package studio

import (
	"github.com/mohamedsoufellou/choreo/internal/networklog"
	"github.com/mohamedsoufellou/choreo/pkg/core"
)

// NetworkLogProvider is implemented by drivers that capture HTTP traffic (CDP / WebView).
type NetworkLogProvider interface {
	NetworkLogSnapshotSince(since int) ([]networklog.Entry, int)
	ClearNetworkLog()
}

// FindNetworkLogProvider returns a NetworkLogProvider from d, unwrapping wrapper drivers.
func FindNetworkLogProvider(d core.Driver) NetworkLogProvider {
	if d == nil {
		return nil
	}
	if p, ok := core.Unwrap(d).(NetworkLogProvider); ok {
		return p
	}
	return nil
}
