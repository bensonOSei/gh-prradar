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
