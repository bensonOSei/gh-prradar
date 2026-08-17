package render

import (
	"strings"
	"testing"
	"time"

	"github.com/bensonOSei/gh-prradar/internal/github"
)

var now = time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)

func TestFormatAge(t *testing.T) {
	cases := []struct {
		at   time.Time
		want string
	}{
		{now.Add(-45 * time.Minute), "45m"},
		{now.Add(-9 * time.Hour), "9h"},
		{now.Add(-72 * time.Hour), "3d"},
		{now.Add(-60 * time.Minute), "1h"},
		{now.Add(-24 * time.Hour), "1d"},
		{now.Add(30 * time.Second), "0m"},
	}
	for _, c := range cases {
		if got := FormatAge(c.at, now); got != c.want {
			t.Fatalf("FormatAge(%v) = %q, want %q", c.at, got, c.want)
		}
	}
}

func sample() ([]github.PR, []github.PR) {
	rr := []github.PR{{ID: 1, Number: 482, Repo: "fidocredit/wallet-be", Title: "Add rate limiting", Author: "amara", CreatedAt: now.Add(-4 * time.Hour), URL: "u1"}}
	mine := []github.PR{{ID: 2, Number: 33, Repo: "bensonOSei/payment-service", Title: "Spike streaming", Author: "me", CreatedAt: now.Add(-26 * time.Hour), IsDraft: true, URL: "u2"}}
	return rr, mine
}

func TestListPlain(t *testing.T) {
	rr, mine := sample()
	out := List(rr, mine, now, false)
	for _, want := range []string{
		"NEEDS MY REVIEW (1)", "wallet-be#482", "Add rate limiting", "amara", "4h",
		"MY OPEN PRS (1)", "payment-service#33", "draft", "1d",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b[") {
		t.Fatal("plain output must contain no ANSI escapes")
	}
}

func TestListColorContainsANSI(t *testing.T) {
	rr, mine := sample()
	if !strings.Contains(List(rr, mine, now, true), "\x1b[") {
		t.Fatal("color output should contain ANSI escapes")
	}
}

func TestListEmpty(t *testing.T) {
	out := List(nil, nil, now, false)
	if !strings.Contains(out, "All clear. Nothing waiting on you.") {
		t.Fatalf("empty output = %q", out)
	}
}

func TestListOneSectionOnly(t *testing.T) {
	rr, _ := sample()
	out := List(rr, nil, now, false)
	if strings.Contains(out, "MY OPEN PRS") {
		t.Fatal("empty section should be omitted")
	}
}

func TestShouldColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	if ShouldColor(true) {
		t.Fatal("NO_COLOR must disable color")
	}
}
