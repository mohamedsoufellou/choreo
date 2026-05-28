package shared_test

import (
	"testing"

	"github.com/mohamedsoufellou/choreo/pkg/driver/shared"
)

func TestParseBoundsAttr(t *testing.T) {
	x, y, w, h, ok := shared.ParseBoundsAttr("[10,20][110,220]")
	if !ok {
		t.Fatal("expected ok")
	}
	if x != 10 || y != 20 || w != 100 || h != 200 {
		t.Fatalf("got (%d,%d,%d,%d)", x, y, w, h)
	}
}

func TestParseBoolAttr(t *testing.T) {
	if !shared.ParseBoolAttr("true") {
		t.Fatal("expected true")
	}
	if shared.ParseBoolAttr("false") {
		t.Fatal("expected false")
	}
}
