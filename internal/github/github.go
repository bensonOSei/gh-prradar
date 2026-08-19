package github

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
)

const (
	QueryMyPRs          = "is:pr is:open author:@me"
	QueryReviewRequests = "is:pr is:open review-requested:@me"
	repoURLPrefix       = "https://api.github.com/repos/"
)

type PR struct {
	ID        int64
	Number    int
	Title     string
	URL       string
	Repo      string
	Author    string
	CreatedAt time.Time
	UpdatedAt time.Time
	IsDraft   bool
}

type Getter interface {
	Get(path string, response interface{}) error
}

type searchUser struct {
	Login string `json:"login"`
}

type searchItem struct {
	ID            int64      `json:"id"`
	Number        int        `json:"number"`
	Title         string     `json:"title"`
	HTMLURL       string     `json:"html_url"`
	RepositoryURL string     `json:"repository_url"`
	Draft         bool       `json:"draft"`
	CreatedAt     string     `json:"created_at"`
	UpdatedAt     string     `json:"updated_at"`
	User          searchUser `json:"user"`
}

type searchResponse struct {
	Items []searchItem `json:"items"`
}

type pullResponse struct {
	Merged bool `json:"merged"`
}

func SearchPath(query, since string) string {
	q := query
	if since != "" {
		q += " updated:>=" + since
	}
	params := []struct {
		key   string
		value string
	}{
		{"q", q},
		{"sort", "updated"},
		{"order", "desc"},
		{"per_page", "50"},
	}
	var parts []string
	for _, p := range params {
		parts = append(parts, p.key+"="+url.QueryEscape(p.value))
	}
	return "search/issues?" + strings.Join(parts, "&")
}

func mapItem(it searchItem) (PR, bool) {
	if !strings.HasPrefix(it.RepositoryURL, repoURLPrefix) {
		return PR{}, false
	}
	created, err1 := time.Parse(time.RFC3339, it.CreatedAt)
	updated, err2 := time.Parse(time.RFC3339, it.UpdatedAt)
	if err1 != nil || err2 != nil {
		return PR{}, false
	}
	return PR{
		ID:        it.ID,
		Number:    it.Number,
		Title:     it.Title,
		URL:       it.HTMLURL,
		Repo:      strings.TrimPrefix(it.RepositoryURL, repoURLPrefix),
		Author:    it.User.Login,
		CreatedAt: created,
		UpdatedAt: updated,
		IsDraft:   it.Draft,
	}, true
}

func Search(c Getter, query, since string) ([]PR, error) {
	var resp searchResponse
	if err := c.Get(SearchPath(query, since), &resp); err != nil {
		return nil, err
	}
	prs := make([]PR, 0, len(resp.Items))
	for _, it := range resp.Items {
		if pr, ok := mapItem(it); ok {
			prs = append(prs, pr)
		}
	}
	return prs, nil
}

func IsMerged(c Getter, repo string, number int) (bool, error) {
	var resp pullResponse
	if err := c.Get(fmt.Sprintf("repos/%s/pulls/%d", repo, number), &resp); err != nil {
		return false, err
	}
	return resp.Merged, nil
}

type ErrKind int

const (
	ErrNetwork ErrKind = iota
	ErrAuth
	ErrRateLimit
)

func Classify(err error) ErrKind {
	var httpErr *api.HTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.StatusCode {
		case 401:
			return ErrAuth
		case 403, 429:
			return ErrRateLimit
		}
	}
	return ErrNetwork
}

func IsNotFound(err error) bool {
	var httpErr *api.HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.StatusCode == 404
	}
	return false
}

func NewClient() (Getter, error) {
	return api.DefaultRESTClient()
}

// Poster is write access, kept separate from Getter so that the ability to
// approve a pull request is an explicit capability a caller must be handed.
type Poster interface {
	Post(path string, body io.Reader, response interface{}) error
}

type File struct {
	Filename string `json:"filename"`
	Status   string `json:"status"`
	Patch    string `json:"patch"`
}

type pullDetailResponse struct {
	Draft        bool   `json:"draft"`
	State        string `json:"state"`
	ChangedFiles int    `json:"changed_files"`
	Head         struct {
		SHA string `json:"sha"`
	} `json:"head"`
}

type PRDetail struct {
	HeadSHA      string
	IsDraft      bool
	State        string
	ChangedFiles int
}

func ListFiles(c Getter, repo string, number int) ([]File, error) {
	var files []File
	path := fmt.Sprintf("repos/%s/pulls/%d/files?per_page=100", repo, number)
	if err := c.Get(path, &files); err != nil {
		return nil, err
	}
	return files, nil
}

func GetPR(c Getter, repo string, number int) (PRDetail, error) {
	var resp pullDetailResponse
	if err := c.Get(fmt.Sprintf("repos/%s/pulls/%d", repo, number), &resp); err != nil {
		return PRDetail{}, err
	}
	return PRDetail{HeadSHA: resp.Head.SHA, IsDraft: resp.Draft, State: resp.State, ChangedFiles: resp.ChangedFiles}, nil
}

// ErrTruncated reports that GitHub returned fewer files than the pull request
// actually changes. The files endpoint truncates silently at one page, so a
// caller that judges a diff must refuse a partial one rather than approve it.
var ErrTruncated = errors.New("pull request file list is incomplete")

// CheckComplete reports whether files covers every file the pull request
// changes. A caller deciding whether to approve must treat an incomplete list
// as a refusal, never as a smaller diff.
func CheckComplete(files []File, changedFiles int) error {
	if len(files) != changedFiles {
		return fmt.Errorf("%w: got %d files, pull request changes %d", ErrTruncated, len(files), changedFiles)
	}
	return nil
}

// Approve submits an approving review pinned to sha. Pinning matters: it is
// what stops a commit that landed after the diff was checked from being
// approved unread.
func Approve(p Poster, repo string, number int, sha string) error {
	body, err := json.Marshal(struct {
		Event    string `json:"event"`
		CommitID string `json:"commit_id"`
	}{Event: "APPROVE", CommitID: sha})
	if err != nil {
		return err
	}
	return p.Post(fmt.Sprintf("repos/%s/pulls/%d/reviews", repo, number), bytes.NewReader(body), nil)
}

func statusIs(err error, code int) bool {
	var httpErr *api.HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.StatusCode == code
	}
	return false
}

func IsUnprocessable(err error) bool { return statusIs(err, 422) }

// IsForbidden reports an HTTP 403 on a write. It deliberately reads 403
// differently from Classify, which treats 403 on a search read as secondary
// rate limiting: on the approve path a 403 means the token may not approve
// this pull request, and retrying will not change that. Pick the helper that
// matches the call site.
func IsForbidden(err error) bool { return statusIs(err, 403) }

// NewRESTClient returns the concrete client, which satisfies both Getter and
// Poster. NewClient stays as it is so existing callers are untouched.
func NewRESTClient() (*api.RESTClient, error) {
	return api.DefaultRESTClient()
}
