package studio

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/mohamedsoufellou/choreo/pkg/config"
)

const (
	providerAnthropic  = "anthropic"
	providerOpenRouter = "openrouter"

	defaultAnthropicModel  = "claude-sonnet-4-20250514"
	defaultOpenRouterModel = "deepseek/deepseek-v4-flash:free"
)

// StudioSettings holds persisted Studio preferences.
type StudioSettings struct {
	Provider        string `json:"provider,omitempty"`
	APIKey          string `json:"apiKey,omitempty"`
	AnthropicAPIKey string `json:"anthropicApiKey,omitempty"` // legacy field name
	Model           string `json:"model,omitempty"`
}

// StudioSettingsPublic is returned to the client (no secrets).
type StudioSettingsPublic struct {
	Provider  string `json:"provider"`
	Model     string `json:"model"`
	HasAPIKey bool   `json:"hasApiKey"`
}

// StudioSettingsUpdate is accepted from the client.
type StudioSettingsUpdate struct {
	Provider        *string `json:"provider,omitempty"`
	APIKey          *string `json:"apiKey,omitempty"`
	AnthropicAPIKey *string `json:"anthropicApiKey,omitempty"` // legacy
	Model           *string `json:"model,omitempty"`
	ClearAPIKey     bool    `json:"clearApiKey,omitempty"`
}

var settingsMu sync.Mutex

func settingsPath() string {
	return filepath.Join(config.GetHome(), "studio-settings.json")
}

func (s StudioSettings) EffectiveAPIKey() string {
	if k := strings.TrimSpace(s.APIKey); k != "" {
		return k
	}
	return strings.TrimSpace(s.AnthropicAPIKey)
}

func (s StudioSettings) EffectiveProvider() string {
	if p := strings.TrimSpace(s.Provider); p != "" {
		return p
	}
	if strings.HasPrefix(strings.TrimSpace(s.Model), "claude") {
		return providerAnthropic
	}
	return providerOpenRouter
}

func (s StudioSettings) EffectiveModel() string {
	if m := strings.TrimSpace(s.Model); m != "" {
		return m
	}
	if s.EffectiveProvider() == providerAnthropic {
		return defaultAnthropicModel
	}
	return defaultOpenRouterModel
}

func normalizeSettings(s *StudioSettings) {
	if strings.TrimSpace(s.Provider) == "" {
		if strings.HasPrefix(strings.TrimSpace(s.Model), "claude") {
			s.Provider = providerAnthropic
		} else {
			s.Provider = providerOpenRouter
		}
	}
	if strings.TrimSpace(s.Model) == "" {
		s.Model = s.EffectiveModel()
	}
	if key := s.EffectiveAPIKey(); key != "" && strings.TrimSpace(s.APIKey) == "" {
		s.APIKey = key
	}
}

// LoadSettings reads studio settings from disk.
func LoadSettings() (StudioSettings, error) {
	path := settingsPath()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return StudioSettings{
				Provider: providerOpenRouter,
				Model:    defaultOpenRouterModel,
			}, nil
		}
		return StudioSettings{}, err
	}
	var s StudioSettings
	if err := json.Unmarshal(data, &s); err != nil {
		return StudioSettings{}, err
	}
	normalizeSettings(&s)
	return s, nil
}

// SaveSettings writes studio settings to disk with restricted permissions.
func SaveSettings(s StudioSettings) error {
	normalizeSettings(&s)
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	path := settingsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func settingsPublic(s StudioSettings) StudioSettingsPublic {
	normalizeSettings(&s)
	return StudioSettingsPublic{
		Provider:  s.EffectiveProvider(),
		Model:     s.EffectiveModel(),
		HasAPIKey: s.EffectiveAPIKey() != "",
	}
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleSettingsGet(w, r)
	case http.MethodPut:
		s.handleSettingsPut(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleSettingsGet(w http.ResponseWriter, _ *http.Request) {
	settingsMu.Lock()
	defer settingsMu.Unlock()

	st, err := LoadSettings()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, settingsPublic(st))
}

func (s *Server) handleSettingsPut(w http.ResponseWriter, r *http.Request) {
	var req StudioSettingsUpdate
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	settingsMu.Lock()
	defer settingsMu.Unlock()

	st, err := LoadSettings()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	if req.ClearAPIKey {
		st.APIKey = ""
		st.AnthropicAPIKey = ""
	} else {
		if req.APIKey != nil {
			key := strings.TrimSpace(*req.APIKey)
			if key != "" {
				st.APIKey = key
				st.AnthropicAPIKey = ""
			}
		} else if req.AnthropicAPIKey != nil {
			key := strings.TrimSpace(*req.AnthropicAPIKey)
			if key != "" {
				st.APIKey = key
				st.AnthropicAPIKey = ""
			}
		}
	}

	if req.Provider != nil {
		provider := strings.TrimSpace(*req.Provider)
		if provider == providerAnthropic || provider == providerOpenRouter {
			st.Provider = provider
		}
	}

	if req.Model != nil {
		model := strings.TrimSpace(*req.Model)
		if model != "" {
			st.Model = model
		}
	}

	if err := SaveSettings(st); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, settingsPublic(st))
}
