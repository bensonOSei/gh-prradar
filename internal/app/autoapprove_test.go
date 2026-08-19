package app

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bensonOSei/gh-prradar/internal/github"
	"github.com/bensonOSei/gh-prradar/internal/state"
)

type fakeAPI struct {
	files      []github.File
	detailJSON string
	getErr     error
	postErr    error
	posts      []string
	getPaths   []string
}

// openDetail is the pull detail an open, non-draft PR returns at head "abc".
// changed_files is 1 so it matches the single file the tests below supply,
// which keeps the truncation guard from tripping on unrelated tests.
const openDetail = `{"state":"open","draft":false,"head":{"sha":"abc"},"changed_files":1}`

func (f *fakeAPI) Get(path string, response interface{}) error {
	f.getPaths = append(f.getPaths, path)
	if f.getErr != nil {
		return f.getErr
	}
	switch r := response.(type) {
	case *[]github.File:
		*r = f.files
	default:
		// The pull detail type is unexported in package github, so it cannot be
		// type-asserted from here. Unmarshalling fills its exported fields all
		// the same, which is all GetPR reads.
		if err := json.Unmarshal([]byte(f.detailJSON), response); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeAPI) Post(path string, body io.Reader, response interface{}) error {
	f.posts = append(f.posts, path)
	return f.postErr
}

func gitopsPR() github.PR {
	return github.PR{ID: 1, Repo: "FidoMoney/engineering-team-gitops", Number: 4495, Title: "bump"}
}

func TestAutoApproveDisabledDoesNothing(t *testing.T) {
	api := &fakeAPI{}
	dir := t.TempDir()
	d := Deps{Client: api, Poster: api, StateDir: dir, ConfigDir: t.TempDir()}
	st := state.State{}
	runAutoApprove(d, []github.PR{gitopsPR()}, &st, time.Now())
	if len(api.getPaths) != 0 || len(api.posts) != 0 {
		t.Fatalf("disabled must make no calls: gets=%v posts=%v", api.getPaths, api.posts)
	}
	if len(st.PendingApprovals) != 0 {
		t.Fatalf("disabled must not pend: %+v", st.PendingApprovals)
	}
}

func TestAutoApproveDryRunPendsButNeverPosts(t *testing.T) {
	cfgDir := t.TempDir()
	if err := state.SaveAutoApprove(cfgDir, state.AutoApproveConfig{Enabled: true, DryRun: true}); err != nil {
		t.Fatal(err)
	}
	api := &fakeAPI{detailJSON: openDetail, files: []github.File{{
		Filename: "overlays/global/dev/kustomization.yaml", Status: "modified",
		Patch: "@@ -1,1 +1,1 @@\n-    newTag: a1\n+    newTag: b2\n",
	}}}
	stateDir := t.TempDir()
	d := Deps{Client: api, Poster: api, StateDir: stateDir, ConfigDir: cfgDir}

	now := time.Now()
	st := state.State{PendingApprovals: []state.PendingApproval{{
		ID: 1, Repo: "FidoMoney/engineering-team-gitops", Number: 4495,
		HeadSHA: "abc", FirstSeenAt: now.Add(-2 * time.Minute),
	}}}
	runAutoApprove(d, []github.PR{gitopsPR()}, &st, now)

	if len(api.posts) != 0 {
		t.Fatalf("dry run must never post: %v", api.posts)
	}
	log := readLog(t, stateDir)
	if !strings.Contains(log, "dry-run") {
		t.Fatalf("dry run must be visible in the log, got:\n%s", log)
	}
}

func TestAutoApproveSkipsForeignRepos(t *testing.T) {
	cfgDir := t.TempDir()
	if err := state.SaveAutoApprove(cfgDir, state.AutoApproveConfig{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	api := &fakeAPI{}
	d := Deps{Client: api, Poster: api, StateDir: t.TempDir(), ConfigDir: cfgDir}
	st := state.State{}
	runAutoApprove(d, []github.PR{{ID: 9, Repo: "acme/web", Number: 3}}, &st, time.Now())
	if len(api.getPaths) != 0 {
		t.Fatalf("a foreign repo must not be fetched at all: %v", api.getPaths)
	}
}

func TestAutoApproveFetchFailureIsContained(t *testing.T) {
	cfgDir := t.TempDir()
	if err := state.SaveAutoApprove(cfgDir, state.AutoApproveConfig{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	api := &fakeAPI{getErr: errors.New("network down")}
	stateDir := t.TempDir()
	d := Deps{Client: api, Poster: api, StateDir: stateDir, ConfigDir: cfgDir}
	st := state.State{}
	runAutoApprove(d, []github.PR{gitopsPR()}, &st, time.Now()) // must not panic
	if len(api.posts) != 0 {
		t.Fatalf("a fetch failure must not approve: %v", api.posts)
	}
}

func TestAutoApproveRefusesTruncatedFileList(t *testing.T) {
	cfgDir := t.TempDir()
	if err := state.SaveAutoApprove(cfgDir, state.AutoApproveConfig{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	// Detail claims 3 changed files; the files endpoint returns only 1.
	api := &fakeAPI{
		detailJSON: `{"state":"open","draft":false,"head":{"sha":"abc"},"changed_files":3}`,
		files: []github.File{{
			Filename: "overlays/global/dev/kustomization.yaml", Status: "modified",
			Patch: "@@ -1,1 +1,1 @@\n-    newTag: a1\n+    newTag: b2\n",
		}},
	}
	stateDir := t.TempDir()
	d := Deps{Client: api, Poster: api, StateDir: stateDir, ConfigDir: cfgDir}
	now := time.Now()
	st := state.State{PendingApprovals: []state.PendingApproval{{
		ID: 1, Repo: "FidoMoney/engineering-team-gitops", Number: 4495,
		HeadSHA: "abc", FirstSeenAt: now.Add(-2 * time.Minute),
	}}}
	runAutoApprove(d, []github.PR{gitopsPR()}, &st, now)

	if len(api.posts) != 0 {
		t.Fatalf("a truncated file list must never be approved: %v", api.posts)
	}
	if len(st.PendingApprovals) != 1 {
		t.Fatalf("the pending entry must survive for a retry, got %+v", st.PendingApprovals)
	}
}

func TestRetainApprovedKeepsRecordAfterPRLeavesReviewSet(t *testing.T) {
	// Submitting a review removes the user from the requested-reviewer set, so
	// a record must survive the pull request vanishing from the search results.
	approved := []state.ApprovedRecord{{ID: 1, HeadSHA: "abc"}}
	got := retainApproved(approved)
	if len(got) != 1 || got[0].ID != 1 {
		t.Fatalf("the guard must survive the pull request leaving the review set, got %+v", got)
	}
}

func TestRetainApprovedCapsGrowth(t *testing.T) {
	approved := make([]state.ApprovedRecord, maxApprovedRecords+50)
	for i := range approved {
		approved[i] = state.ApprovedRecord{ID: int64(i), HeadSHA: "sha"}
	}
	got := retainApproved(approved)
	if len(got) != maxApprovedRecords {
		t.Fatalf("want %d records, got %d", maxApprovedRecords, len(got))
	}
	// Oldest dropped first, so the newest record must survive.
	if got[len(got)-1].ID != int64(maxApprovedRecords+49) {
		t.Fatalf("newest record was dropped: %+v", got[len(got)-1])
	}
	if got[0].ID != 50 {
		t.Fatalf("want the oldest 50 dropped, first surviving ID is %d", got[0].ID)
	}
}

func TestAutoApproveDoesNotApproveTwiceOnReRequest(t *testing.T) {
	cfgDir, stateDir := t.TempDir(), t.TempDir()
	if err := state.SaveAutoApprove(cfgDir, state.AutoApproveConfig{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	api := &fakeAPI{detailJSON: openDetail, files: []github.File{{
		Filename: "overlays/global/dev/kustomization.yaml", Status: "modified",
		Patch: "@@ -1,1 +1,1 @@\n-    newTag: a1\n+    newTag: b2\n",
	}}}
	d := Deps{Client: api, Poster: api, StateDir: stateDir, ConfigDir: cfgDir}
	pr := []github.PR{gitopsPR()}
	now := time.Now()

	st := state.State{PendingApprovals: []state.PendingApproval{{
		ID: 1, Repo: "FidoMoney/engineering-team-gitops", Number: 4495,
		HeadSHA: "abc", FirstSeenAt: now.Add(-2 * time.Minute),
	}}}
	runAutoApprove(d, pr, &st, now)
	if len(api.posts) != 1 {
		t.Fatalf("want one approval, got %d", len(api.posts))
	}

	// The pull request drops out of the review-request set, as GitHub does after
	// a review is submitted.
	runAutoApprove(d, nil, &st, now.Add(2*time.Minute))

	// A human re-requests review on the SAME head.
	runAutoApprove(d, pr, &st, now.Add(10*time.Minute))
	runAutoApprove(d, pr, &st, now.Add(20*time.Minute))
	if len(api.posts) != 1 {
		t.Fatalf("re-requested review on an unchanged head must not approve again, got %d approvals", len(api.posts))
	}
}

func readLog(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "poll.log"))
	if err != nil {
		return ""
	}
	return string(b)
}
