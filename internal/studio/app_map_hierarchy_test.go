package studio

import "testing"

func TestParseHierarchyIOSXML(t *testing.T) {
	elements, activity, screen := parseHierarchy([]byte(sampleIOSHierarchy))
	if screen != "Settings" {
		t.Fatalf("screen = %q, want Settings", screen)
	}
	if activity != "" {
		t.Fatalf("activity = %q, want empty on iOS sample", activity)
	}
	if len(elements) < 2 {
		t.Fatalf("expected at least 2 elements, got %d: %+v", len(elements), elements)
	}
	foundGeneral := false
	for _, el := range elements {
		if el.Text == "General" {
			foundGeneral = true
			break
		}
	}
	if !foundGeneral {
		t.Fatalf("expected General element, got %+v", elements)
	}
}

func TestDeriveScreenKeyFromIOSHierarchy(t *testing.T) {
	elements, activity, screen := parseHierarchy([]byte(sampleIOSHierarchy))
	key := deriveScreenKey(activity, screen, elements, nil)
	if key != "settings" {
		t.Fatalf("screen key = %q, want settings", key)
	}
}

func TestParseHierarchyAndroidXML(t *testing.T) {
	const androidXML = `<?xml version="1.0" encoding="UTF-8"?>
<hierarchy rotation="0">
  <node package="com.android.settings" text="" resource-id="" class="android.widget.FrameLayout" bounds="[0,0][1080,1920]" clickable="false" enabled="true">
    <node text="Network &amp; internet" resource-id="android:id/title" class="android.widget.TextView" enabled="true"/>
  </node>
</hierarchy>`
	elements, activity, _ := parseHierarchy([]byte(androidXML))
	if activity != "com.android.settings" {
		t.Fatalf("activity = %q", activity)
	}
	if len(elements) == 0 {
		t.Fatal("expected elements")
	}
}
