package visualregression

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// BaselineStore manages visual regression baselines
type BaselineStore struct {
	baseDir string // e.g., CHOREO_HOME/baselines/
}

// NewBaselineStore creates a new BaselineStore rooted at <choreoHome>/baselines/
func NewBaselineStore(choreoHome string) *BaselineStore {
	return &BaselineStore{
		baseDir: filepath.Join(choreoHome, "baselines"),
	}
}

// BaselineKey generates a unique key for a flow+step+device combination
func BaselineKey(flowName string, stepIndex int, device string) string {
	raw := fmt.Sprintf("%s|step_%d|%s", flowName, stepIndex, device)
	hash := sha256.Sum256([]byte(raw))
	// Use readable prefix + short hash for filesystem friendliness
	safe := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, flowName)
	if len(safe) > 30 {
		safe = safe[:30]
	}
	return fmt.Sprintf("%s_step%d_%s", safe, stepIndex, hex.EncodeToString(hash[:6]))
}

// GetBaselinePath returns the path where a baseline image is stored
func (s *BaselineStore) GetBaselinePath(key string) string {
	return filepath.Join(s.baseDir, key+".png")
}

// HasBaseline checks if a baseline exists for the given key
func (s *BaselineStore) HasBaseline(key string) bool {
	_, err := os.Stat(s.GetBaselinePath(key))
	return err == nil
}

// SaveBaseline stores a screenshot as the new baseline
func (s *BaselineStore) SaveBaseline(key string, screenshotPath string) error {
	if err := os.MkdirAll(s.baseDir, 0o755); err != nil {
		return fmt.Errorf("create baselines dir: %w", err)
	}
	return copyFile(screenshotPath, s.GetBaselinePath(key))
}

// UpdateBaseline replaces existing baseline with new screenshot
func (s *BaselineStore) UpdateBaseline(key string, screenshotPath string) error {
	return s.SaveBaseline(key, screenshotPath)
}

// DeleteBaseline removes a baseline
func (s *BaselineStore) DeleteBaseline(key string) error {
	return os.Remove(s.GetBaselinePath(key))
}

// ListBaselines returns all baseline keys
func (s *BaselineStore) ListBaselines() ([]string, error) {
	entries, err := os.ReadDir(s.baseDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var keys []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".png") {
			keys = append(keys, strings.TrimSuffix(e.Name(), ".png"))
		}
	}
	return keys, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}
