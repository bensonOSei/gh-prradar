package diff

import (
	"github.com/bensonOSei/gh-prradar/internal/github"
	"github.com/bensonOSei/gh-prradar/internal/state"
)

func idSet(ids []int64) map[int64]bool {
	m := make(map[int64]bool, len(ids))
	for _, id := range ids {
		m[id] = true
	}
	return m
}

func NewReviewRequests(seen []int64, current []github.PR) []github.PR {
	seenSet := idSet(seen)
	var out []github.PR
	for _, pr := range current {
		if !seenSet[pr.ID] {
			out = append(out, pr)
		}
	}
	return out
}

func UpdatedSeen(seen []int64, current []github.PR) []int64 {
	out := make([]int64, 0, len(current))
	for _, pr := range current {
		out = append(out, pr.ID)
	}
	return out
}

func DisappearedMyPRs(prev []state.PRRef, current []github.PR) []state.PRRef {
	currentIDs := make(map[int64]bool, len(current))
	for _, pr := range current {
		currentIDs[pr.ID] = true
	}
	var out []state.PRRef
	for _, ref := range prev {
		if !currentIDs[ref.ID] {
			out = append(out, ref)
		}
	}
	return out
}

func ToRefs(prs []github.PR) []state.PRRef {
	refs := make([]state.PRRef, 0, len(prs))
	for _, pr := range prs {
		refs = append(refs, state.PRRef{ID: pr.ID, Number: pr.Number, Repo: pr.Repo, Title: pr.Title, URL: pr.URL})
	}
	return refs
}
