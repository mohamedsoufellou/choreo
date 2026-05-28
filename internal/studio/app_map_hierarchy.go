package studio

import (
	"github.com/mohamedsoufellou/choreo/internal/devicectl"
)

const maxExtractElements = 60

const sampleIOSHierarchy = `<AppiumAUT>
  <XCUIElementTypeApplication type="XCUIElementTypeApplication" name="TestApp" enabled="true" visible="true">
    <XCUIElementTypeNavigationBar type="XCUIElementTypeNavigationBar" name="Settings" label="Settings" enabled="true" visible="true"/>
    <XCUIElementTypeCell type="XCUIElementTypeCell" label="General" enabled="true" visible="true"/>
    <XCUIElementTypeCell type="XCUIElementTypeCell" label="Wi-Fi" enabled="true" visible="true"/>
  </XCUIElementTypeApplication>
</AppiumAUT>`

// extractElementsFromHierarchy parses hierarchy JSON or XML into deduplicated interactive elements.
func extractElementsFromHierarchy(raw []byte) []DiscoveredElement {
	elements, _, _ := parseHierarchy(raw)
	return elements
}

func parseHierarchy(raw []byte) (elements []DiscoveredElement, activity, screen string) {
	el, activity, screen := devicectl.ParseHierarchy(raw)
	out := make([]DiscoveredElement, len(el))
	for i, e := range el {
		out[i] = DiscoveredElement{
			Text: e.Text,
			ID:   e.ID,
			Role: e.Role,
			X:    e.X,
			Y:    e.Y,
		}
	}
	return out, activity, screen
}

func screenFromContext(device map[string]any) (activity, screen string) {
	if device == nil {
		return "", ""
	}
	if v, ok := device["currentActivity"].(string); ok {
		activity = v
	}
	if v, ok := device["currentScreen"].(string); ok {
		screen = v
	}
	return activity, screen
}

func mergeDeviceScreenContext(device map[string]any, activity, screen string) map[string]any {
	if activity == "" && screen == "" {
		return device
	}
	if device == nil {
		device = map[string]any{}
	}
	if activity != "" {
		device["currentActivity"] = activity
	}
	if screen != "" {
		device["currentScreen"] = screen
	}
	return device
}
