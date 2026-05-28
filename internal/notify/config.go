package notify

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// LoadConfig reads notification config from CHOREO_HOME/notifications.json.
func LoadConfig(choreoHome string) (Config, error) {
	path := filepath.Join(choreoHome, "notifications.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, nil // Default empty config
		}
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// SaveConfig writes notification config to CHOREO_HOME/notifications.json.
func SaveConfig(choreoHome string, cfg Config) error {
	path := filepath.Join(choreoHome, "notifications.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}
