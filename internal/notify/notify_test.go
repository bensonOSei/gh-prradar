package notify

import (
	"strings"
	"testing"
)

func TestReviewRequestNotification(t *testing.T) {
	n := ReviewRequestNotification("amara", "fidocredit/wallet-be", 482, "Add rate limiting", "https://x/pr")
	if n.Title != "Review requested: amara on wallet-be#482" {
		t.Fatalf("title = %q", n.Title)
	}
	if n.Body != "Add rate limiting" || n.URL != "https://x/pr" {
		t.Fatalf("bad notification: %+v", n)
	}
}

func TestMergedNotification(t *testing.T) {
	n := MergedNotification("bensonOSei/pr-radar", 12, "Redesign popup")
	if n.Title != "Merged: pr-radar#12" {
		t.Fatalf("title = %q", n.Title)
	}
}

func TestTerminalNotifierArgs(t *testing.T) {
	args := TerminalNotifierArgs(Notification{Title: "T", Body: "B", URL: "https://u"})
	joined := strings.Join(args, " ")
	for _, want := range []string{"-title T", "-message B", "-open https://u", "-group prradar"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args %v missing %q", args, want)
		}
	}
	if strings.Contains(joined, "-sender") {
		t.Fatalf("args must not contain -sender flag: %v", args)
	}
}

func TestTerminalNotifierArgsNoURL(t *testing.T) {
	joined := strings.Join(TerminalNotifierArgs(Notification{Title: "T", Body: "B"}), " ")
	if strings.Contains(joined, "-open") {
		t.Fatal("no -open flag expected without URL")
	}
}

func TestOsascriptArgsEscapes(t *testing.T) {
	args := OsascriptArgs(Notification{Title: `He said "hi"`, Body: `back\slash`})
	script := args[len(args)-1]
	if !strings.Contains(script, `He said \"hi\"`) {
		t.Fatalf("quotes not escaped: %q", script)
	}
	if !strings.Contains(script, `back\\slash`) {
		t.Fatalf("backslash not escaped: %q", script)
	}
	if args[0] != "-e" {
		t.Fatalf("args = %v", args)
	}
}
