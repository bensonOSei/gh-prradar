package app

import (
	"fmt"
	"time"

	"github.com/bensonOSei/gh-prradar/internal/autoapprove"
	"github.com/bensonOSei/gh-prradar/internal/github"
	"github.com/bensonOSei/gh-prradar/internal/state"
)

func logAA(dir, format string, args ...interface{}) {
	_ = state.AppendLog(dir, "autoapprove "+fmt.Sprintf(format, args...))
}

// gather fetches the detail Step needs for each review request in the target
// repository. A fetch failure is carried on the candidate rather than raised,
// so that one unreachable pull request cannot disturb the others.
func gather(d Deps, rr []github.PR) []autoapprove.Candidate {
	var out []autoapprove.Candidate
	for _, pr := range rr {
		if pr.Repo != autoapprove.Repo {
			continue
		}
		detail, err := github.GetPR(d.Client, pr.Repo, pr.Number)
		if err != nil {
			out = append(out, autoapprove.Candidate{
				PR:  autoapprove.PR{ID: pr.ID, Repo: pr.Repo, Number: pr.Number},
				Err: err,
			})
			continue
		}
		files, err := github.ListFiles(d.Client, pr.Repo, pr.Number)
		if err != nil {
			out = append(out, autoapprove.Candidate{
				PR:  autoapprove.PR{ID: pr.ID, Repo: pr.Repo, Number: pr.Number},
				Err: err,
			})
			continue
		}
		if err := github.CheckComplete(files, detail.ChangedFiles); err != nil {
			out = append(out, autoapprove.Candidate{
				PR:  autoapprove.PR{ID: pr.ID, Repo: pr.Repo, Number: pr.Number},
				Err: err,
			})
			continue
		}
		mapped := make([]autoapprove.File, 0, len(files))
		for _, f := range files {
			mapped = append(mapped, autoapprove.File{
				Filename: f.Filename, Status: f.Status, Patch: f.Patch,
			})
		}
		out = append(out, autoapprove.Candidate{
			PR: autoapprove.PR{
				ID: pr.ID, Repo: pr.Repo, Number: pr.Number,
				HeadSHA: detail.HeadSHA, IsDraft: detail.IsDraft, State: detail.State,
			},
			Files: mapped,
		})
	}
	return out
}

// runAutoApprove is deliberately total: it reports problems to the log and
// returns, because the notification path must keep working even when approval
// is broken.
func runAutoApprove(d Deps, rr []github.PR, prev *state.State, now time.Time) {
	cfg := state.LoadAutoApprove(d.ConfigDir)
	if !cfg.Enabled {
		return
	}

	candidates := gather(d, rr)
	for _, c := range candidates {
		if c.Err != nil {
			logAA(d.StateDir, "fetch failed for %s#%d: %v", c.PR.Repo, c.PR.Number, c.Err)
		}
	}

	decisions, next := autoapprove.Step(prev.PendingApprovals, prev.Approved, candidates, now)
	approved := prev.Approved

	for _, dec := range decisions {
		switch dec.Action {
		case autoapprove.ActionPend:
			logAA(d.StateDir, "pending: %s#%d @%s", dec.Repo, dec.Number, dec.HeadSHA)
		case autoapprove.ActionReset:
			logAA(d.StateDir, "reset: %s#%d (%s)", dec.Repo, dec.Number, dec.Reason)
		case autoapprove.ActionDrop:
			logAA(d.StateDir, "skip: %s#%d (%s)", dec.Repo, dec.Number, dec.Reason)
		case autoapprove.ActionApprove:
			if cfg.DryRun {
				logAA(d.StateDir, "dry-run would approve: %s#%d @%s", dec.Repo, dec.Number, dec.HeadSHA)
				// Keep it pending so the dry run keeps reporting it.
				next = append(next, state.PendingApproval{
					ID: dec.ID, Repo: dec.Repo, Number: dec.Number,
					HeadSHA: dec.HeadSHA, FirstSeenAt: now.Add(-autoapprove.MinWait),
				})
				continue
			}
			err := github.Approve(d.Poster, dec.Repo, dec.Number, dec.HeadSHA)
			switch {
			case err == nil:
				logAA(d.StateDir, "approved: %s#%d @%s", dec.Repo, dec.Number, dec.HeadSHA)
				approved = append(approved, state.ApprovedRecord{ID: dec.ID, HeadSHA: dec.HeadSHA})
			case github.IsUnprocessable(err):
				// Already approved, or the sha is gone. Retrying cannot help.
				logAA(d.StateDir, "approve rejected for %s#%d: %v", dec.Repo, dec.Number, err)
				approved = append(approved, state.ApprovedRecord{ID: dec.ID, HeadSHA: dec.HeadSHA})
			case github.IsForbidden(err):
				logAA(d.StateDir, "not permitted to approve %s#%d: %v", dec.Repo, dec.Number, err)
			default:
				logAA(d.StateDir, "approve failed for %s#%d: %v", dec.Repo, dec.Number, err)
				// Stay pending and try again next poll.
				next = append(next, state.PendingApproval{
					ID: dec.ID, Repo: dec.Repo, Number: dec.Number,
					HeadSHA: dec.HeadSHA, FirstSeenAt: now.Add(-autoapprove.MinWait),
				})
			}
		}
	}

	prev.PendingApprovals = next
	prev.Approved = retainApproved(approved)
}

// maxApprovedRecords bounds the idempotency guard. A record stops a second
// approval of a head this tool already approved, which matters most when a
// human re-requests review on an unchanged head: that is a request for human
// eyes, and the bot must not answer it again. Records cannot be pruned when a
// pull request leaves the review-request set, because submitting a review is
// itself what removes the user from that set. The cap keeps the state file
// bounded instead.
const maxApprovedRecords = 200

// retainApproved keeps the most recent approval records, oldest dropped first.
func retainApproved(approved []state.ApprovedRecord) []state.ApprovedRecord {
	if len(approved) <= maxApprovedRecords {
		return approved
	}
	return append([]state.ApprovedRecord(nil), approved[len(approved)-maxApprovedRecords:]...)
}
