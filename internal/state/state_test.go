package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := State{
		SeenReviewRequestIDs: []int64{1, 2},
		OpenMyPRs:            []PRRef{{ID: 3, Number: 9, Repo: "a/b", Title: "t", URL: "u"}},
		LastPollAt:           time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC),
		FirstRunDone:         true,
	}
	if err := SaveState(dir, s); err != nil {
		t.Fatal(err)
	}
	got, err := LoadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.SeenReviewRequestIDs) != 2 || len(got.OpenMyPRs) != 1 || !got.FirstRunDone {
		t.Fatalf("round trip mismatch: %+v", got)
	}
	if !got.LastPollAt.Equal(s.LastPollAt) {
		t.Fatalf("time mismatch: %v", got.LastPollAt)
	}
}

func TestLoadStateMissingFile(t *testing.T) {
	got, err := LoadState(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got.FirstRunDone {
		t.Fatal("zero state expected")
	}
}

func TestSaveStateLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	if err := SaveState(dir, State{FirstRunDone: true}); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "state.json" {
		t.Fatalf("unexpected dir contents: %v", entries)
	}
}

func TestWindowDaysDefaultAndZero(t *testing.T) {
	dir := t.TempDir()
	if got := LoadWindowDays(dir); got != 7 {
		t.Fatalf("default = %d, want 7", got)
	}
	if err := SaveWindowDays(dir, 0); err != nil {
		t.Fatal(err)
	}
	if got := LoadWindowDays(dir); got != 0 {
		t.Fatalf("explicit zero = %d, want 0", got)
	}
	if err := SaveWindowDays(dir, 30); err != nil {
		t.Fatal(err)
	}
	if got := LoadWindowDays(dir); got != 30 {
		t.Fatalf("got %d, want 30", got)
	}
}

func TestAppendLog(t *testing.T) {
	dir := t.TempDir()
	if err := AppendLog(dir, "first"); err != nil {
		t.Fatal(err)
	}
	if err := AppendLog(dir, "second"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "poll.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !containsAll(string(b), "first", "second") {
		t.Fatalf("log = %q", b)
	}
}

func TestAutoApproveDefaultsOff(t *testing.T) {
	dir := t.TempDir()
	c := LoadAutoApprove(dir)
	if c.Enabled || c.DryRun {
		t.Fatalf("absent config must mean off, got %+v", c)
	}
}

func TestSaveAutoApprovePreservesWindow(t *testing.T) {
	dir := t.TempDir()
	if err := SaveWindowDays(dir, 14); err != nil {
		t.Fatal(err)
	}
	if err := SaveAutoApprove(dir, AutoApproveConfig{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if got := LoadWindowDays(dir); got != 14 {
		t.Fatalf("window clobbered: got %d, want 14", got)
	}
	if c := LoadAutoApprove(dir); !c.Enabled || c.DryRun {
		t.Fatalf("got %+v, want enabled only", c)
	}
}

func TestSaveWindowDaysPreservesAutoApprove(t *testing.T) {
	dir := t.TempDir()
	if err := SaveAutoApprove(dir, AutoApproveConfig{Enabled: true, DryRun: true}); err != nil {
		t.Fatal(err)
	}
	if err := SaveWindowDays(dir, 3); err != nil {
		t.Fatal(err)
	}
	c := LoadAutoApprove(dir)
	if !c.Enabled || !c.DryRun {
		t.Fatalf("auto-approve clobbered: got %+v", c)
	}
}

func TestStateRoundTripsPendingAndApproved(t *testing.T) {
	dir := t.TempDir()
	seen := time.Date(2026, 8, 19, 9, 14, 2, 0, time.UTC)
	in := State{
		PendingApprovals: []PendingApproval{{ID: 1, Repo: "a/b", Number: 7, HeadSHA: "abc", FirstSeenAt: seen}},
		Approved:         []ApprovedRecord{{ID: 2, HeadSHA: "def"}},
	}
	if err := SaveState(dir, in); err != nil {
		t.Fatal(err)
	}
	out, err := LoadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.PendingApprovals) != 1 || out.PendingApprovals[0].HeadSHA != "abc" {
		t.Fatalf("pending lost: %+v", out.PendingApprovals)
	}
	if !out.PendingApprovals[0].FirstSeenAt.Equal(seen) {
		t.Fatalf("timestamp lost: %v", out.PendingApprovals[0].FirstSeenAt)
	}
	if len(out.Approved) != 1 || out.Approved[0].ID != 2 {
		t.Fatalf("approved lost: %+v", out.Approved)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		found := false
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
