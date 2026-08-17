package github

import (
	"errors"
	"fmt"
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
