package studio

import (
	"testing"

	"github.com/mohamedsoufellou/choreo/internal/devicectl"
)

func TestCenterFromBoundsString(t *testing.T) {
	x, y := devicectl.CenterFromBoundsString("[100,200][300,400]")
	if x != 200 || y != 300 {
		t.Fatalf("center = (%d,%d), want (200,300)", x, y)
	}
}

func TestExtractElementsWithBounds(t *testing.T) {
	raw := []byte(`<hierarchy>
  <node text="Login" resource-id="btn_login" bounds="[100,200][300,400]" clickable="true"/>
</hierarchy>`)
	els := extractElementsFromHierarchy(raw)
	if len(els) != 1 {
		t.Fatalf("elements = %d, want 1", len(els))
	}
	if els[0].X != 200 || els[0].Y != 300 {
		t.Fatalf("center = (%d,%d), want (200,300)", els[0].X, els[0].Y)
	}
}
