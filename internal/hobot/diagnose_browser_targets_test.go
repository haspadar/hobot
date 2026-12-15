package hobot

import (
	"testing"

	"github.com/chromedp/cdproto/target"
)

func TestDiagnosticInternalBrowserUI(t *testing.T) {
	const internalURL = "chrome://omnibox-popup.top-chrome/omnibox_popup_aim.html"
	tests := []struct {
		name   string
		kind   string
		url    string
		exempt bool
	}{
		{"omnibox", "browser_ui", internalURL, true},
		{"page", "page", internalURL, false},
		{"popup", "page", "http://127.0.0.1/popup", false},
		{"worker", "worker", internalURL, false},
		{"shared worker", "shared_worker", internalURL, false},
		{"service worker", "service_worker", internalURL, false},
		{"frame", "iframe", internalURL, false},
		{"unknown", "future_type", internalURL, false},
		{"empty type", "", internalURL, false},
		{"other UI", "browser_ui", "chrome://settings/", false},
		{"external UI", "browser_ui", "https://example.invalid/omnibox_popup_aim.html", false},
		{"empty URL", "browser_ui", "", false},
		{"query", "browser_ui", internalURL + "?page=1", false},
		{"fragment", "browser_ui", internalURL + "#page", false},
		{"suffix", "browser_ui", internalURL + "/extra", false},
		{"lookalike host", "browser_ui", "chrome://omnibox-popup.top-chrome.invalid/omnibox_popup_aim.html", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, waiting := range []bool{false, true} {
				attached := target.EventAttachedToTarget{
					TargetInfo:         &target.Info{Type: tt.kind, URL: tt.url},
					WaitingForDebugger: waiting,
				}
				if got := diagnosticInternalBrowserUI(attached.TargetInfo); got != tt.exempt {
					t.Fatalf("waiting=%t: exempt=%t, want %t", waiting, got, tt.exempt)
				}
			}
		})
	}
}
