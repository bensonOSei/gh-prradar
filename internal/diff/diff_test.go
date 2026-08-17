package diff

import (
	"testing"

	"github.com/bensonOSei/gh-prradar/internal/github"
	"github.com/bensonOSei/gh-prradar/internal/state"
)

func pr(id int64) github.PR {
	return github.PR{ID: id, Number: int(id), Repo: "a/b", Title: "t", URL: "u"}
}

func TestNewReviewRequests(t *testing.T) {
	got := NewReviewRequests([]int64{1, 2}, []github.PR{pr(1), pr(3)})
	if len(got) != 1 || got[0].ID != 3 {
		t.Fatalf("got %+v, want only ID 3", got)
	}
}

func TestNewReviewRequestsEmptySeen(t *testing.T) {
	got := NewReviewRequests(nil, []github.PR{pr(1)})
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestUpdatedSeenPrunesAndAdds(t *testing.T) {
	got := UpdatedSeen([]int64{1, 2}, []github.PR{pr(2), pr(3)})
	want := map[int64]bool{2: true, 3: true}
	if len(got) != 2 || !want[got[0]] || !want[got[1]] {
		t.Fatalf("got %v, want {2,3}", got)
	}
}

func TestDisappearedMyPRs(t *testing.T) {
	prev := []state.PRRef{{ID: 1, Repo: "a/b", Number: 1}, {ID: 2, Repo: "a/b", Number: 2}}
	got := DisappearedMyPRs(prev, []github.PR{pr(2)})
	if len(got) != 1 || got[0].ID != 1 {
		t.Fatalf("got %+v, want only ID 1", got)
	}
}

func TestToRefs(t *testing.T) {
	refs := ToRefs([]github.PR{pr(5)})
	if len(refs) != 1 || refs[0].ID != 5 || refs[0].Repo != "a/b" {
		t.Fatalf("got %+v", refs)
	}
}
