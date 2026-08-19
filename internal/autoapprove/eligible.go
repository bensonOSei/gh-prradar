package autoapprove

import (
	"fmt"
	"path"
)

// Repo is the only repository this feature will ever act on. The pattern
// "*-team-gitops" is deliberately not matched: one repository was named, and
// broadening that is a decision, not an inference.
const Repo = "FidoMoney/engineering-team-gitops"

type File struct {
	Filename string
	Status   string
	Patch    string
}

type PR struct {
	ID      int64
	Repo    string
	Number  int
	HeadSHA string
	IsDraft bool
	State   string
}

// Eligible reports whether pr changes nothing but image tags and comments in
// kustomization.yaml files. The second return value explains a refusal, and is
// written to the log so a pull request that unexpectedly waits can be accounted
// for without re-deriving the rule.
func Eligible(pr PR, files []File) (bool, string) {
	if pr.Repo != Repo {
		return false, fmt.Sprintf("repo %s is not %s", pr.Repo, Repo)
	}
	if pr.State != "open" {
		return false, fmt.Sprintf("pull request is %s", pr.State)
	}
	if pr.IsDraft {
		return false, "pull request is a draft"
	}
	if len(files) == 0 {
		return false, "no files in the diff"
	}

	totalTags := 0
	for _, f := range files {
		if f.Status != "modified" {
			return false, fmt.Sprintf("file %s has status %s, want modified", f.Filename, f.Status)
		}
		if path.Base(f.Filename) != "kustomization.yaml" {
			return false, fmt.Sprintf("file is not kustomization.yaml: %s", f.Filename)
		}
		if f.Patch == "" {
			return false, fmt.Sprintf("no readable patch for %s", f.Filename)
		}
		tags, other := ClassifyPatch(f.Patch)
		if other > 0 {
			return false, fmt.Sprintf("%s changes %d line(s) that are not a tag or a comment", f.Filename, other)
		}
		totalTags += tags
	}
	if totalTags == 0 {
		return false, "no newTag change, so this is not a deploy"
	}
	return true, ""
}
