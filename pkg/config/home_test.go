package config

import (
	"path/filepath"
	"testing"
)

func TestGetHome_ChoreoHomeEnv(t *testing.T) {
	ResetHome()
	t.Setenv(EnvChoreoHome, "/choreo/path")
	t.Setenv(EnvLegacyHome, "")

	got := GetHome()
	if got != "/choreo/path" {
		t.Errorf("GetHome() = %q, want %q", got, "/choreo/path")
	}
}

func TestGetHome_EnvVar_Legacy(t *testing.T) {
	ResetHome()
	t.Setenv(EnvChoreoHome, "")
	t.Setenv(EnvLegacyHome, "/custom/path")

	got := GetHome()
	if got != "/custom/path" {
		t.Errorf("GetHome() = %q, want %q", got, "/custom/path")
	}
}

func TestGetHome_ChoreoHomeOverridesLegacy(t *testing.T) {
	ResetHome()
	t.Setenv(EnvChoreoHome, "/choreo/wins")
	t.Setenv(EnvLegacyHome, "/legacy/loses")

	got := GetHome()
	if got != "/choreo/wins" {
		t.Errorf("GetHome() = %q, want %q", got, "/choreo/wins")
	}
}

func TestGetHome_EnvVarTakesPrecedence(t *testing.T) {
	ResetHome()
	t.Setenv(EnvChoreoHome, "/override")
	t.Setenv(EnvLegacyHome, "/ignored-when-choreo-set")

	got := GetHome()
	if got != "/override" {
		t.Errorf("GetHome() = %q, want %q", got, "/override")
	}
}

func TestGetHome_FallbackToCwd(t *testing.T) {
	ResetHome()
	t.Setenv(EnvChoreoHome, "")
	t.Setenv(EnvLegacyHome, "")

	got := GetHome()
	if got == "" {
		t.Error("GetHome() returned empty string")
	}
}

func TestGetHome_Cached(t *testing.T) {
	ResetHome()
	t.Setenv(EnvChoreoHome, "/first")
	t.Setenv(EnvLegacyHome, "")

	first := GetHome()

	t.Setenv(EnvChoreoHome, "/second")
	second := GetHome()

	if first != second {
		t.Errorf("GetHome() not cached: first=%q, second=%q", first, second)
	}
}

func TestGetCacheDir(t *testing.T) {
	ResetHome()
	t.Setenv(EnvChoreoHome, "/test/home")
	t.Setenv(EnvLegacyHome, "")

	got := GetCacheDir()
	want := filepath.Join("/test/home", "cache")
	if got != want {
		t.Errorf("GetCacheDir() = %q, want %q", got, want)
	}
}

func TestGetDriversDir(t *testing.T) {
	ResetHome()
	t.Setenv(EnvChoreoHome, "/test/home")
	t.Setenv(EnvLegacyHome, "")

	tests := []struct {
		platform string
		want     string
	}{
		{"ios", filepath.Join("/test/home", "drivers", "ios")},
		{"android", filepath.Join("/test/home", "drivers", "android")},
	}

	for _, tt := range tests {
		ResetHome()
		t.Setenv(EnvChoreoHome, "/test/home")
		t.Setenv(EnvLegacyHome, "")

		got := GetDriversDir(tt.platform)
		if got != tt.want {
			t.Errorf("GetDriversDir(%q) = %q, want %q", tt.platform, got, tt.want)
		}
	}
}

func TestResolveHome_BinaryRelative(t *testing.T) {
	tmpDir := t.TempDir()

	ResetHome()
	t.Setenv(EnvChoreoHome, tmpDir)
	t.Setenv(EnvLegacyHome, "")

	got := GetHome()
	if got != tmpDir {
		t.Errorf("GetHome() = %q, want %q", got, tmpDir)
	}
}
