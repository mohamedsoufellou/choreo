package devicectl

import (
	"github.com/mohamedsoufellou/choreo/pkg/device"
	"github.com/mohamedsoufellou/choreo/pkg/simulator"
)

// DeviceSummary describes a connected or available device.
type DeviceSummary struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	State    string `json:"state"`
	Type     string `json:"type"`
}

// ListDevices returns booted Android devices/emulators and iOS simulators.
func ListDevices() ([]DeviceSummary, error) {
	out := []DeviceSummary{}

	if android, err := device.ListDevices(); err == nil {
		for _, d := range android {
			if d.State != "device" {
				continue
			}
			devType := d.Type
			if devType == "" {
				devType = "device"
			}
			out = append(out, DeviceSummary{
				ID:       d.Serial,
				Name:     d.Serial,
				Platform: "android",
				State:    d.State,
				Type:     devType,
			})
		}
	}

	if sims, err := simulator.ListIOSSimulators(); err == nil {
		for _, sim := range sims {
			if sim.State != "Booted" {
				continue
			}
			out = append(out, DeviceSummary{
				ID:       sim.UDID,
				Name:     sim.Name,
				Platform: "ios",
				State:    "booted",
				Type:     "simulator",
			})
		}
	}

	return out, nil
}
