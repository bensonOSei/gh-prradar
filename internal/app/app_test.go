package app

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/bensonOSei/gh-prradar/internal/github"
	"github.com/bensonOSei/gh-prradar/internal/notify"
	"github.com/bensonOSei/gh-prradar/internal/state"
)

var now = time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)

type fakeClient struct {
	responses map[string]func(interface{})
	err       error
}

func (f *fakeClient) Get(path string, response interface{}) error {
	if f.err != nil {
		return f.err
	}
	for prefix, fill := range f.responses {
		if strings.HasPrefix(path, prefix) {
			fill(response)
			return nil
		}
	}
	return nil
}

// searchFill builds a responder for search paths; requires exported test hook:
// github package exposes nothing extra - we fill via the concrete response type
// by matching on the query substring in the path.
func deps(t *testing.T, c github.Getter) (Deps, *[]notify.Notification) {
	t.Helper()
	var sent []notify.Notification
	return Deps{
		Client:    c,
		Notify:    func(n notify.Notification) error { sent = append(sent, n); return nil },
		Now:       func() time.Time { return now },
		StateDir:  t.TempDir(),
		ConfigDir: t.TempDir(),
	}, &sent
}

func TestSinceDate(t *testing.T) {
	if got := SinceDate(now, 7); got != "2026-08-07" {
		t.Fatalf("got %q", got)
	}
	if got := SinceDate(now, 0); got != "" {
		t.Fatalf("windowDays 0 should mean no since, got %q", got)
	}
}

func TestPollFirstRunSeedsSilently(t *testing.T) {
	c := &fakeClient{responses: map[string]func(interface{}){}} // empty results
	d, sent := deps(t, c)
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 0 {
		t.Fatalf("first run must not notify, sent %+v", *sent)
	}
	s, _ := state.LoadState(d.StateDir)
	if !s.FirstRunDone {
		t.Fatal("FirstRunDone should be set")
	}
	if !s.LastPollAt.Equal(now) {
		t.Fatalf("LastPollAt = %v", s.LastPollAt)
	}
}

func TestPollNotifiesNewReviewRequest(t *testing.T) {
	d, sent := deps(t, searchClient(nil, nil))
	// Seed: first run done, nothing seen.
	if err := state.SaveState(d.StateDir, state.State{FirstRunDone: true}); err != nil {
		t.Fatal(err)
	}
	d.Client = searchClient([]github.PR{{ID: 9, Number: 5, Repo: "a/b", Title: "Review me", Author: "amara", URL: "https://u"}}, nil)
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 || !strings.Contains((*sent)[0].Title, "Review requested") {
		t.Fatalf("sent = %+v", *sent)
	}
	// Second poll with same data: no repeat notification.
	*sent = nil
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 0 {
		t.Fatalf("repeat poll must not re-notify, sent %+v", *sent)
	}
}

func TestPollNotifiesMergedPR(t *testing.T) {
	d, sent := deps(t, nil)
	if err := state.SaveState(d.StateDir, state.State{
		FirstRunDone: true,
		OpenMyPRs:    []state.PRRef{{ID: 7, Number: 3, Repo: "a/b", Title: "Ship it", URL: "u"}},
	}); err != nil {
		t.Fatal(err)
	}
	c := searchClient(nil, nil) // PR 7 no longer in results
	c.merged = map[string]bool{"repos/a/b/pulls/3": true}
	d.Client = c
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 || !strings.Contains((*sent)[0].Title, "Merged: b#3") {
		t.Fatalf("sent = %+v", *sent)
	}
}

func TestPollClosedUnmergedIsSilent(t *testing.T) {
	d, sent := deps(t, nil)
	_ = state.SaveState(d.StateDir, state.State{
		FirstRunDone: true,
		OpenMyPRs:    []state.PRRef{{ID: 7, Number: 3, Repo: "a/b", Title: "t", URL: "u"}},
	})
	c := searchClient(nil, nil)
	c.merged = map[string]bool{"repos/a/b/pulls/3": false}
	d.Client = c
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 0 {
		t.Fatalf("closed-unmerged must be silent, sent %+v", *sent)
	}
}

func TestPollMergedCheckTransientErrorRetainsRefForRetry(t *testing.T) {
	d, sent := deps(t, nil)
	seed := state.State{
		FirstRunDone: true,
		OpenMyPRs:    []state.PRRef{{ID: 7, Number: 3, Repo: "a/b", Title: "Ship it", URL: "u"}},
	}
	if err := state.SaveState(d.StateDir, seed); err != nil {
		t.Fatal(err)
	}

	// Poll 1: PR disappeared from mine, merged check fails transiently (500).
	c := searchClient(nil, nil)
	c.mergedErr = map[string]error{"repos/a/b/pulls/3": &api.HTTPError{StatusCode: 500}}
	d.Client = c
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 0 {
		t.Fatalf("transient merged-check error must not notify, sent %+v", *sent)
	}
	s, err := state.LoadState(d.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ref := range s.OpenMyPRs {
		if ref.ID == 7 {
			found = true
		}
	}
	if !found {
		t.Fatalf("ref must be retained in state for retry, got %+v", s.OpenMyPRs)
	}

	// Poll 2: same state, merged check now succeeds with merged=true.
	*sent = nil
	c2 := searchClient(nil, nil)
	c2.merged = map[string]bool{"repos/a/b/pulls/3": true}
	d.Client = c2
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 || !strings.Contains((*sent)[0].Title, "Merged: b#3") {
		t.Fatalf("want exactly one Merged notification on retry, sent %+v", *sent)
	}
}

func TestPollMergedCheckNotFoundDropsRefSilently(t *testing.T) {
	d, sent := deps(t, nil)
	seed := state.State{
		FirstRunDone: true,
		OpenMyPRs:    []state.PRRef{{ID: 7, Number: 3, Repo: "a/b", Title: "Ship it", URL: "u"}},
	}
	if err := state.SaveState(d.StateDir, seed); err != nil {
		t.Fatal(err)
	}

	c := searchClient(nil, nil)
	c.mergedErr = map[string]error{"repos/a/b/pulls/3": &api.HTTPError{StatusCode: 404}}
	d.Client = c
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 0 {
		t.Fatalf("404 on merged check must not notify, sent %+v", *sent)
	}
	s, err := state.LoadState(d.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range s.OpenMyPRs {
		if ref.ID == 7 {
			t.Fatalf("ref must NOT be retained when merged check 404s, got %+v", s.OpenMyPRs)
		}
	}
}

func TestPollAuthErrorThrottled(t *testing.T) {
	d, sent := deps(t, &fakeClient{err: &api.HTTPError{StatusCode: 401}})
	_ = state.SaveState(d.StateDir, state.State{FirstRunDone: true})
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 {
		t.Fatalf("want 1 auth notification, got %+v", *sent)
	}
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 {
		t.Fatalf("second auth error within an hour must not notify again, got %d", len(*sent))
	}
}

func TestPollNetworkErrorSilentAndStatePreserved(t *testing.T) {
	d, sent := deps(t, &fakeClient{err: errors.New("dial tcp")})
	seed := state.State{FirstRunDone: true, SeenReviewRequestIDs: []int64{1}}
	_ = state.SaveState(d.StateDir, seed)
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 0 {
		t.Fatalf("network error must not notify, got %+v", *sent)
	}
	s, _ := state.LoadState(d.StateDir)
	if len(s.SeenReviewRequestIDs) != 1 {
		t.Fatalf("state must be preserved, got %+v", s)
	}
}

// searchClient returns a fake whose search responses contain the given PRs.
type stubClient struct {
	rr, mine  []github.PR
	merged    map[string]bool
	mergedErr map[string]error
}

func searchClient(rr, mine []github.PR) *stubClient {
	return &stubClient{rr: rr, mine: mine}
}

func (s *stubClient) Get(path string, response interface{}) error {
	if err, ok := s.mergedErr[path]; ok {
		return err
	}
	if v, ok := s.merged[path]; ok {
		// pullResponse is unexported in github pkg; fill via JSON round trip below.
		fillJSON(response, map[string]interface{}{"merged": v})
		return nil
	}
	if strings.Contains(path, "review-requested") {
		fillJSON(response, searchJSON(s.rr))
		return nil
	}
	if strings.Contains(path, "author") {
		fillJSON(response, searchJSON(s.mine))
		return nil
	}
	return nil
}

func fillJSON(target interface{}, value interface{}) {
	b, _ := json.Marshal(value)
	_ = json.Unmarshal(b, target)
}

func searchJSON(prs []github.PR) map[string]interface{} {
	items := make([]map[string]interface{}, 0, len(prs))
	for _, pr := range prs {
		items = append(items, map[string]interface{}{
			"id": pr.ID, "number": pr.Number, "title": pr.Title,
			"html_url":       pr.URL,
			"repository_url": "https://api.github.com/repos/" + pr.Repo,
			"draft":          pr.IsDraft,
			"created_at":     "2026-08-14T08:00:00Z",
			"updated_at":     "2026-08-14T08:00:00Z",
			"user":           map[string]interface{}{"login": pr.Author},
		})
	}
	return map[string]interface{}{"items": items}
}
