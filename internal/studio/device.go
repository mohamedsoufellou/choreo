package studio

import "github.com/mohamedsoufellou/choreo/internal/devicectl"

// listDevices returns Android and iOS devices available for attachment.
func listDevices() ([]DeviceSummary, error) {
	devices, err := devicectl.ListDevices()
	if err != nil {
		return nil, err
	}
	out := make([]DeviceSummary, len(devices))
	for i, d := range devices {
		out[i] = DeviceSummary{
			ID:       d.ID,
			Name:     d.Name,
			Platform: d.Platform,
			State:    d.State,
			Type:     d.Type,
		}
	}
	return out, nil
}
