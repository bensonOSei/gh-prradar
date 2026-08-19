package autoapprove

import (
	"errors"
	"testing"
	"time"

	"github.com/bensonOSei/gh-prradar/internal/state"
)

var base = time.Date(2026, 8, 19, 9, 0, 0, 0, time.UTC)

func candidate(sha string) Candidate {
	return Candidate{
		PR:    PR{ID: 1, Repo: Repo, Number: 4495, HeadSHA: sha, State: "open"},
		Files: []File{tagFile("overlays/global/dev/kustomization.yaml")},
	}
}

func TestStepFirstSightingPendsAndDoesNotApprove(t *testing.T) {
	decisions, pending := Step(nil, nil, []Candidate{candidate("abc")}, base)
	if len(decisions) != 1 || decisions[0].Action != ActionPend {
		t.Fatalf("want one pend, got %+v", decisions)
	}
	if len(pending) != 1 || pending[0].HeadSHA != "abc" || !pending[0].FirstSeenAt.Equal(base) {
		t.Fatalf("bad pending: %+v", pending)
	}
}

func TestStepDoesNotApproveBeforeMinWait(t *testing.T) {
	prev := []state.PendingApproval{{ID: 1, Repo: Repo, Number: 4495, HeadSHA: "abc", FirstSeenAt: base}}
	decisions, pending := Step(prev, nil, []Candidate{candidate("abc")}, base.Add(59*time.Second))
	for _, d := range decisions {
		if d.Action == ActionApprove {
			t.Fatal("approved before the minimum wait")
		}
	}
	if len(pending) != 1 {
		t.Fatalf("pending must survive: %+v", pending)
	}
}

func TestStepApprovesAfterMinWait(t *testing.T) {
	prev := []state.PendingApproval{{ID: 1, Repo: Repo, Number: 4495, HeadSHA: "abc", FirstSeenAt: base}}
	decisions, pending := Step(prev, nil, []Candidate{candidate("abc")}, base.Add(MinWait))
	if len(decisions) != 1 || decisions[0].Action != ActionApprove {
		t.Fatalf("want approve, got %+v", decisions)
	}
	if decisions[0].HeadSHA != "abc" {
		t.Fatalf("approval must pin the verified sha, got %q", decisions[0].HeadSHA)
	}
	if len(pending) != 0 {
		t.Fatalf("pending must clear after approval: %+v", pending)
	}
}

func TestStepResetsWhenHeadMoves(t *testing.T) {
	prev := []state.PendingApproval{{ID: 1, Repo: Repo, Number: 4495, HeadSHA: "abc", FirstSeenAt: base}}
	decisions, pending := Step(prev, nil, []Candidate{candidate("zzz")}, base.Add(2*time.Minute))
	if len(decisions) != 1 || decisions[0].Action != ActionReset {
		t.Fatalf("want reset, got %+v", decisions)
	}
	if len(pending) != 1 || pending[0].HeadSHA != "zzz" || !pending[0].FirstSeenAt.Equal(base.Add(2*time.Minute)) {
		t.Fatalf("timer must restart on the new sha: %+v", pending)
	}
}

func TestStepDoesNotReapproveSameHead(t *testing.T) {
	approved := []state.ApprovedRecord{{ID: 1, HeadSHA: "abc"}}
	decisions, pending := Step(nil, approved, []Candidate{candidate("abc")}, base)
	if len(decisions) != 0 {
		t.Fatalf("already-approved head must be a no-op, got %+v", decisions)
	}
	if len(pending) != 0 {
		t.Fatalf("want no pending, got %+v", pending)
	}
}

func TestStepRependsWhenApprovedPRGetsNewCommit(t *testing.T) {
	approved := []state.ApprovedRecord{{ID: 1, HeadSHA: "abc"}}
	decisions, pending := Step(nil, approved, []Candidate{candidate("def")}, base)
	if len(decisions) != 1 || decisions[0].Action != ActionPend {
		t.Fatalf("a new head is a new decision, got %+v", decisions)
	}
	if len(pending) != 1 {
		t.Fatalf("want pending on the new head: %+v", pending)
	}
}

func TestStepDropsPendingWhenNoLongerEligible(t *testing.T) {
	prev := []state.PendingApproval{{ID: 1, Repo: Repo, Number: 4495, HeadSHA: "abc", FirstSeenAt: base}}
	bad := Candidate{
		PR: PR{ID: 1, Repo: Repo, Number: 4495, HeadSHA: "abc", State: "open"},
		Files: []File{{Filename: "overlays/dev/patches/configmap.yaml", Status: "modified",
			Patch: "@@ -1,1 +1,1 @@\n-  A: \"false\"\n+  A: \"true\"\n"}},
	}
	decisions, pending := Step(prev, nil, []Candidate{bad}, base.Add(2*time.Minute))
	if len(decisions) != 1 || decisions[0].Action != ActionDrop {
		t.Fatalf("want drop, got %+v", decisions)
	}
	if decisions[0].Reason == "" {
		t.Fatal("a drop must say why")
	}
	if len(pending) != 0 {
		t.Fatalf("pending must clear: %+v", pending)
	}
}

func TestStepKeepsPendingWhenDetailFetchFailed(t *testing.T) {
	prev := []state.PendingApproval{{ID: 1, Repo: Repo, Number: 4495, HeadSHA: "abc", FirstSeenAt: base}}
	failed := Candidate{PR: PR{ID: 1, Repo: Repo, Number: 4495}, Err: errors.New("network down")}
	decisions, pending := Step(prev, nil, []Candidate{failed}, base.Add(2*time.Minute))
	for _, d := range decisions {
		if d.Action == ActionApprove || d.Action == ActionDrop {
			t.Fatalf("a fetch failure must not decide anything: %+v", d)
		}
	}
	if len(pending) != 1 || !pending[0].FirstSeenAt.Equal(base) {
		t.Fatalf("pending must survive untouched: %+v", pending)
	}
}

func TestStepDropsPendingThatLeftTheReviewSet(t *testing.T) {
	prev := []state.PendingApproval{{ID: 99, Repo: Repo, Number: 1, HeadSHA: "abc", FirstSeenAt: base}}
	decisions, pending := Step(prev, nil, nil, base.Add(2*time.Minute))
	if len(decisions) != 1 || decisions[0].Action != ActionDrop {
		t.Fatalf("want drop, got %+v", decisions)
	}
	if len(pending) != 0 {
		t.Fatalf("pending must clear: %+v", pending)
	}
}

func TestStepIgnoresIneligibleCandidateEntirely(t *testing.T) {
	other := Candidate{
		PR:    PR{ID: 5, Repo: "acme/web", Number: 2, HeadSHA: "abc", State: "open"},
		Files: []File{tagFile("overlays/dev/kustomization.yaml")},
	}
	decisions, pending := Step(nil, nil, []Candidate{other}, base)
	if len(decisions) != 0 || len(pending) != 0 {
		t.Fatalf("a foreign repo must produce nothing, got %+v / %+v", decisions, pending)
	}
}
