package config

import (
	"os"
	"path/filepath"
	"sync"
)

// EnvChoreoHome is the primary environment variable for the Choreo home directory.
const EnvChoreoHome = "CHOREO_HOME"

// EnvLegacyHome is retained for backwards compatibility when migrating layouts from older Choreo setups.
const EnvLegacyHome = "MAESTRO_RUNNER_HOME"

var (
	homeOnce sync.Once
	homeDir  string
)

// GetHome returns the Choreo home directory (drivers, cache layout).
//
// Resolution order:
//
//  1. $CHOREO_HOME
//  2. $MAESTRO_RUNNER_HOME (legacy compatibility)
//  3. Parent of the binary's directory (if binary is in <home>/bin/)
//  4. Current working directory (development fallback)
func GetHome() string {
	homeOnce.Do(func() {
		homeDir = resolveHome()
	})
	return homeDir
}

// GetCacheDir returns <home>/cache.
func GetCacheDir() string {
	return filepath.Join(GetHome(), "cache")
}

// GetDriversDir returns <home>/drivers/<platform>.
func GetDriversDir(platform string) string {
	return filepath.Join(GetHome(), "drivers", platform)
}

func resolveHome() string {
	if env := os.Getenv(EnvChoreoHome); env != "" {
		return env
	}
	if env := os.Getenv(EnvLegacyHome); env != "" {
		return env
	}

	// Binary-relative: if binary is at <home>/bin/choreo, use <home>
	if execPath, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(execPath); err == nil {
			execPath = resolved
		}
		binDir := filepath.Dir(execPath)
		if filepath.Base(binDir) == "bin" {
			return filepath.Dir(binDir)
		}
	}

	// Current working directory
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}

	return "."
}

// ResetHome resets the cached home directory (for testing).
func ResetHome() {
	homeOnce = sync.Once{}
	homeDir = ""
}
