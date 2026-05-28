//go:build !gui

package cli

import "errors"

// openGUIWindow is the no-cgo stub used by default builds. The real
// implementation lives in gui_window_gui.go behind `//go:build gui`.
//
// Returning an error here means `choreo studio --gui` fails fast with a clear
// message instead of silently falling back to a browser tab.
func openGUIWindow(_ string, _ string) error {
	return errors.New("this choreo build was not compiled with -tags gui; rebuild with `make build-gui` or run without --gui")
}

// guiAvailable lets callers decide between native window and browser without
// importing the build-tagged file directly.
func guiAvailable() bool { return false }
