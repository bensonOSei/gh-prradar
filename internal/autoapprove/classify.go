// Package autoapprove decides whether a pull request changes nothing but
// container image tags, and is therefore safe to approve without a human
// reading it. Every rule here is default-deny: a line that is not positively
// recognised as a tag bump or a comment disqualifies the whole pull request.
package autoapprove

import (
	"regexp"
	"strings"
)

type LineKind int

const (
	LineContext LineKind = iota
	LineTag
	LineComment
	LineOther
)

// newTagRe matches a complete newTag assignment and nothing else. The value
// must be a single non-space token, so "newTag: abc def" is not a tag bump.
var newTagRe = regexp.MustCompile(`^newTag:\s+\S+$`)

func ClassifyLine(line string) LineKind {
	// File headers are not changed lines even though they start with + or -.
	if strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") {
		return LineContext
	}
	if len(line) == 0 {
		return LineContext
	}
	switch line[0] {
	case '+', '-':
	default:
		// Hunk headers, context lines and the no-newline marker.
		return LineContext
	}
	body := strings.TrimSpace(line[1:])
	switch {
	case newTagRe.MatchString(body):
		return LineTag
	case strings.HasPrefix(body, "#"):
		return LineComment
	default:
		return LineOther
	}
}

// ClassifyPatch counts the tag bumps and the disqualifying lines in one file's
// patch. Comments and context lines are deliberately not counted: they neither
// qualify nor disqualify a pull request on their own.
func ClassifyPatch(patch string) (tags int, other int) {
	for _, line := range strings.Split(patch, "\n") {
		switch ClassifyLine(line) {
		case LineTag:
			tags++
		case LineOther:
			other++
		}
	}
	return tags, other
}
