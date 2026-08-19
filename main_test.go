package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestDispatchUnknownCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	code := dispatch([]string{"bogus"}, &out, &errOut)
	if code != 1 {
		t.Fatalf("want exit 1, got %d", code)
	}
	if !strings.Contains(errOut.String(), "unknown command") {
		t.Fatalf("stderr = %q, want unknown command message", errOut.String())
	}
}

func TestDispatchHelp(t *testing.T) {
	var out, errOut bytes.Buffer
	code := dispatch([]string{"help"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("want exit 0, got %d", code)
	}
	for _, cmd := range []string{"list", "poll", "daemon"} {
		if !strings.Contains(out.String(), cmd) {
			t.Fatalf("help output missing %q", cmd)
		}
	}
}

func TestDispatchAutoApproveRejectsBadArgs(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := dispatch([]string{"autoapprove"}, &out, &errOut); code != 1 {
		t.Fatalf("bare autoapprove should fail, got %d", code)
	}
	if !strings.Contains(errOut.String(), "enable") {
		t.Fatalf("usage should list the subcommands, got %q", errOut.String())
	}
	errOut.Reset()
	if code := dispatch([]string{"autoapprove", "bogus"}, &out, &errOut); code != 1 {
		t.Fatalf("unknown subcommand should fail, got %d", code)
	}
}

func TestUsageMentionsAutoApprove(t *testing.T) {
	if !strings.Contains(usage, "autoapprove") {
		t.Fatal("usage must document the autoapprove command")
	}
}
