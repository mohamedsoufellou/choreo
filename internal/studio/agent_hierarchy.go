package studio

import "github.com/mohamedsoufellou/choreo/internal/devicectl"

// compactHierarchy turns raw hierarchy JSON into a concise text summary for the LLM.
func compactHierarchy(raw []byte) string {
	return devicectl.CompactHierarchy(raw)
}
