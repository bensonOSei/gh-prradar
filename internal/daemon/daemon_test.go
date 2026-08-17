package daemon

import (
	"strings"
	"testing"
)

func TestPlist(t *testing.T) {
	p := Plist("/opt/homebrew/bin/gh", "/Users/x/.local/state/prradar/launchd.log")
	for _, want := range []string{
		"<key>Label</key>",
		"<string>com.benson.prradar</string>",
		"<string>/opt/homebrew/bin/gh</string>",
		"<string>prradar</string>",
		"<string>poll</string>",
		"<key>StartInterval</key>",
		"<integer>120</integer>",
		"<key>RunAtLoad</key>",
		"<string>/Users/x/.local/state/prradar/launchd.log</string>",
		"<key>PATH</key>",
		"/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin",
	} {
		if !strings.Contains(p, want) {
			t.Fatalf("plist missing %q:\n%s", want, p)
		}
	}
}
