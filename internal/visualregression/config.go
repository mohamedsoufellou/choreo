package visualregression

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config holds visual regression settings
type Config struct {
	Enabled       bool     `json:"enabled"`
	Threshold     float64  `json:"threshold"`      // diff % threshold (default 0.1)
	FailOnDiff    bool     `json:"fail_on_diff"`   // if true, fail the step; if false, just warn
	IgnoreRegions []Region `json:"ignore_regions"` // regions to skip (status bar, clock, etc.)
	AutoBaseline  bool     `json:"auto_baseline"`  // auto-save baseline if none exists
}

// Region defines a rectangular area to ignore during comparison
type Region struct {
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Label  string `json:"label"` // e.g., "status_bar", "clock"
}

// DefaultConfig returns the default visual regression configuration
func DefaultConfig() Config {
	return Config{
		Enabled:      false,
		Threshold:    0.1,
		FailOnDiff:   false,
		AutoBaseline: true,
	}
}

// LoadConfig reads the visual regression config from <choreoHome>/visual-regression.json
func LoadConfig(choreoHome string) (Config, error) {
	path := filepath.Join(choreoHome, "visual-regression.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultConfig(), nil
		}
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// SaveConfig writes the visual regression config to <choreoHome>/visual-regression.json
func SaveConfig(choreoHome string, cfg Config) error {
	path := filepath.Join(choreoHome, "visual-regression.json")
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
