package render

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/bensonOSei/gh-prradar/internal/github"
)

const (
	ansiReset = "\x1b[0m"
	ansiBold  = "\x1b[1m"
	ansiDim   = "\x1b[2m"
	ansiGreen = "\x1b[32m"
)

func FormatAge(t, now time.Time) string {
	mins := int(now.Sub(t).Minutes())
	if mins < 0 {
		mins = 0
	}
	if mins < 60 {
		return fmt.Sprintf("%dm", mins)
	}
	hours := mins / 60
	if hours < 24 {
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dd", hours/24)
}

func ShouldColor(isTTY bool) bool {
	if _, set := os.LookupEnv("NO_COLOR"); set {
		return false
	}
	return isTTY
}

func shortRepo(full string) string {
	if i := strings.LastIndex(full, "/"); i >= 0 {
		return full[i+1:]
	}
	return full
}

type styler struct{ on bool }

func (s styler) wrap(code, text string) string {
	if !s.on {
		return text
	}
	return code + text + ansiReset
}

func section(b *strings.Builder, st styler, title string, prs []github.PR, showAuthor bool, now time.Time) {
	if len(prs) == 0 {
		return
	}
	b.WriteString(st.wrap(ansiBold, fmt.Sprintf("%s (%d)", title, len(prs))))
	b.WriteString("\n")
	for _, pr := range prs {
		ref := fmt.Sprintf("%s#%d", shortRepo(pr.Repo), pr.Number)
		dot := st.wrap(ansiGreen, "●")
		if pr.IsDraft {
			dot = st.wrap(ansiDim, "○")
		}
		line := fmt.Sprintf("  %s %-28s %s", dot, ref, pr.Title)
		meta := ""
		if showAuthor {
			meta += "  " + pr.Author
		}
		meta += "  " + FormatAge(pr.CreatedAt, now)
		if pr.IsDraft {
			meta += "  draft"
		}
		b.WriteString(line)
		b.WriteString(st.wrap(ansiDim, meta))
		b.WriteString("\n")
	}
	b.WriteString("\n")
}

func List(reviewRequests, myPRs []github.PR, now time.Time, color bool) string {
	st := styler{on: color}
	if len(reviewRequests) == 0 && len(myPRs) == 0 {
		return "All clear. Nothing waiting on you.\n"
	}
	var b strings.Builder
	b.WriteString("\n")
	section(&b, st, "NEEDS MY REVIEW", reviewRequests, true, now)
	section(&b, st, "MY OPEN PRS", myPRs, false, now)
	return b.String()
}
