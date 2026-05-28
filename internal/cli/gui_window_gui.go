//go:build gui

package cli

import (
	webview "github.com/webview/webview_go"
)

// openGUIWindow opens a native OS window pointing at url. Blocks until the
// user closes the window.
//
// Implementation notes:
//   - Uses webview_go (WebKit on macOS, WebKit2GTK on Linux, WebView2 on
//     Windows). Requires cgo, which is why this file is gated by `//go:build
//     gui`.
//   - The window is created on the main goroutine; webview is not safe to
//     call from arbitrary goroutines, so callers must invoke this from main.
//   - Default size is 1280x820, big enough for the launcher and the studio.
func openGUIWindow(url string, title string) error {
	w := webview.New(false)
	if w == nil {
		// Returning nil-error path: webview.New returns nil only when the
		// platform webview cannot be initialised (e.g. missing WebKit2GTK).
		// We surface that as an error so the caller can fall back to a
		// browser tab.
		return errWebviewInitFailed
	}
	defer w.Destroy()

	w.SetTitle(title)
	w.SetSize(1280, 820, webview.HintNone)
	w.Navigate(url)
	w.Run()
	return nil
}

// guiAvailable lets the studio command pick the native path when this build
// includes webview support.
func guiAvailable() bool { return true }

// errWebviewInitFailed is returned when webview.New cannot create a window.
var errWebviewInitFailed = webviewError("webview initialisation failed; ensure WebKit (macOS), WebKit2GTK (Linux), or WebView2 (Windows) is available")

type webviewError string

func (e webviewError) Error() string { return string(e) }
