package autoapprove

import (
	"time"

	"github.com/bensonOSei/gh-prradar/internal/state"
)

// MinWait is the settling time between noticing an eligible pull request and
// approving it. The poll interval is longer than this, so in practice a pull
// request is approved on the poll after the one that noticed it.
const MinWait = 60 * time.Second

type Action int

const (
	ActionPend Action = iota
	ActionApprove
	ActionReset
	ActionDrop
	ActionSkip
)

type Decision struct {
	Action  Action
	Repo    string
	Number  int
	ID      int64
	HeadSHA string
	Reason  string
}

// Candidate is a review request paired with its freshly fetched detail.
type Candidate struct {
	PR    PR
	Files []File
	Err   error // non-nil when detail could not be fetched this poll
}

func findPending(pending []state.PendingApproval, id int64) (state.PendingApproval, bool) {
	for _, p := range pending {
		if p.ID == id {
			return p, true
		}
	}
	return state.PendingApproval{}, false
}

func approvedSHA(approved []state.ApprovedRecord, id int64) (string, bool) {
	for _, a := range approved {
		if a.ID == id {
			return a.HeadSHA, true
		}
	}
	return "", false
}

// Step decides what the poller should do about each candidate this tick, and
// returns the pending set to persist. It is pure: the caller performs the
// approvals and the logging.
func Step(pending []state.PendingApproval, approved []state.ApprovedRecord,
	candidates []Candidate, now time.Time) ([]Decision, []state.PendingApproval) {

	var decisions []Decision
	var next []state.PendingApproval
	seen := make(map[int64]bool, len(candidates))

	for _, c := range candidates {
		// A candidate whose detail could not be fetched is left exactly as it
		// was: a transient network failure must not drop a pending entry or
		// approve anything.
		if c.Err != nil {
			if p, ok := findPending(pending, c.PR.ID); ok {
				seen[c.PR.ID] = true
				next = append(next, p)
			}
			continue
		}

		ok, reason := Eligible(c.PR, c.Files)
		prev, wasPending := findPending(pending, c.PR.ID)
		if wasPending {
			seen[c.PR.ID] = true
		}

		if !ok {
			// Only report a drop for something we were actually tracking.
			// Ineligible pull requests we never pended are simply not ours.
			if wasPending {
				decisions = append(decisions, Decision{
					Action: ActionDrop, Repo: c.PR.Repo, Number: c.PR.Number,
					ID: c.PR.ID, HeadSHA: c.PR.HeadSHA, Reason: reason,
				})
			}
			continue
		}

		if sha, done := approvedSHA(approved, c.PR.ID); done && sha == c.PR.HeadSHA {
			continue // already approved at this exact head
		}

		if !wasPending {
			decisions = append(decisions, Decision{
				Action: ActionPend, Repo: c.PR.Repo, Number: c.PR.Number,
				ID: c.PR.ID, HeadSHA: c.PR.HeadSHA,
			})
			next = append(next, state.PendingApproval{
				ID: c.PR.ID, Repo: c.PR.Repo, Number: c.PR.Number,
				HeadSHA: c.PR.HeadSHA, FirstSeenAt: now,
			})
			continue
		}

		if prev.HeadSHA != c.PR.HeadSHA {
			decisions = append(decisions, Decision{
				Action: ActionReset, Repo: c.PR.Repo, Number: c.PR.Number,
				ID: c.PR.ID, HeadSHA: c.PR.HeadSHA,
				Reason: "head moved " + prev.HeadSHA + " to " + c.PR.HeadSHA,
			})
			next = append(next, state.PendingApproval{
				ID: c.PR.ID, Repo: c.PR.Repo, Number: c.PR.Number,
				HeadSHA: c.PR.HeadSHA, FirstSeenAt: now,
			})
			continue
		}

		if now.Sub(prev.FirstSeenAt) < MinWait {
			next = append(next, prev) // still settling
			continue
		}

		decisions = append(decisions, Decision{
			Action: ActionApprove, Repo: c.PR.Repo, Number: c.PR.Number,
			ID: c.PR.ID, HeadSHA: c.PR.HeadSHA,
		})
	}

	// Anything pending that no longer appears as a candidate has left the
	// review-request set: the review was withdrawn, or the pull request closed.
	for _, p := range pending {
		if !seen[p.ID] {
			decisions = append(decisions, Decision{
				Action: ActionDrop, Repo: p.Repo, Number: p.Number,
				ID: p.ID, HeadSHA: p.HeadSHA,
				Reason: "no longer awaiting review",
			})
		}
	}

	return decisions, next
}
