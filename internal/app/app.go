package app

import (
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/bensonOSei/gh-prradar/internal/diff"
	"github.com/bensonOSei/gh-prradar/internal/github"
	"github.com/bensonOSei/gh-prradar/internal/notify"
	"github.com/bensonOSei/gh-prradar/internal/render"
	"github.com/bensonOSei/gh-prradar/internal/state"
)

type Deps struct {
	Client    github.Getter
	Poster    github.Poster
	Notify    func(notify.Notification) error
	Now       func() time.Time
	StateDir  string
	ConfigDir string
}

func SinceDate(now time.Time, windowDays int) string {
	if windowDays <= 0 {
		return ""
	}
	return now.UTC().AddDate(0, 0, -windowDays).Format("2006-01-02")
}

func FetchBoth(c github.Getter, since string) ([]github.PR, []github.PR, error) {
	rr, err := github.Search(c, github.QueryReviewRequests, since)
	if err != nil {
		return nil, nil, err
	}
	mine, err := github.Search(c, github.QueryMyPRs, since)
	if err != nil {
		return nil, nil, err
	}
	return rr, mine, nil
}

func ResolveWindow(args []string, configDir string) (int, error) {
	fs := flag.NewFlagSet("prradar", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	window := fs.Int("window", -1, "activity window in days (0 = no limit)")
	if err := fs.Parse(args); err != nil {
		return 0, err
	}
	if *window >= 0 {
		if err := state.SaveWindowDays(configDir, *window); err != nil {
			return 0, err
		}
		return *window, nil
	}
	return state.LoadWindowDays(configDir), nil
}

func List(d Deps, windowDays int, color bool, stdout io.Writer) error {
	rr, mine, err := FetchBoth(d.Client, SinceDate(d.Now(), windowDays))
	if err != nil {
		switch github.Classify(err) {
		case github.ErrAuth:
			return fmt.Errorf("Not logged in to GitHub. Run: gh auth login")
		case github.ErrRateLimit:
			return fmt.Errorf("GitHub rate limit hit. Wait a minute and try again.")
		default:
			return fmt.Errorf("could not reach GitHub: %v", err)
		}
	}
	fmt.Fprint(stdout, render.List(rr, mine, d.Now(), color))
	return nil
}

func Poll(d Deps, windowDays int) error {
	prev, err := state.LoadState(d.StateDir)
	if err != nil {
		return err
	}
	now := d.Now()

	rr, mine, err := FetchBoth(d.Client, SinceDate(now, windowDays))
	if err != nil {
		switch github.Classify(err) {
		case github.ErrAuth:
			if now.Sub(prev.LastAuthErrorNotify) >= time.Hour {
				_ = d.Notify(notify.AuthErrorNotification())
				prev.LastAuthErrorNotify = now
				return state.SaveState(d.StateDir, prev)
			}
			return nil
		default:
			_ = state.AppendLog(d.StateDir, fmt.Sprintf("poll failed: %v", err))
			return nil
		}
	}

	var retained []state.PRRef
	if prev.FirstRunDone {
		for _, pr := range diff.NewReviewRequests(prev.SeenReviewRequestIDs, rr) {
			_ = d.Notify(notify.ReviewRequestNotification(pr.Author, pr.Repo, pr.Number, pr.Title, pr.URL))
		}
		for _, ref := range diff.DisappearedMyPRs(prev.OpenMyPRs, mine) {
			merged, err := github.IsMerged(d.Client, ref.Repo, ref.Number)
			if err != nil {
				if !github.IsNotFound(err) {
					_ = state.AppendLog(d.StateDir, fmt.Sprintf("merged check failed for %s#%d: %v", ref.Repo, ref.Number, err))
					retained = append(retained, ref)
				}
				continue
			}
			if merged {
				_ = d.Notify(notify.MergedNotification(ref.Repo, ref.Number, ref.Title))
			}
		}
	}

	runAutoApprove(d, rr, &prev, now)

	next := state.State{
		SeenReviewRequestIDs: diff.UpdatedSeen(prev.SeenReviewRequestIDs, rr),
		OpenMyPRs:            append(diff.ToRefs(mine), retained...),
		LastPollAt:           now,
		LastAuthErrorNotify:  prev.LastAuthErrorNotify,
		FirstRunDone:         true,
		PendingApprovals:     prev.PendingApprovals,
		Approved:             prev.Approved,
	}
	return state.SaveState(d.StateDir, next)
}
