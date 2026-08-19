package github

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/cli/go-gh/v2/pkg/api"
)

type fakeGetter struct {
	gotPath string
	fill    func(response interface{})
	err     error
}

func (f *fakeGetter) Get(path string, response interface{}) error {
	f.gotPath = path
	if f.err != nil {
		return f.err
	}
	if f.fill != nil {
		f.fill(response)
	}
	return nil
}

func TestSearchPath(t *testing.T) {
	got := SearchPath(QueryMyPRs, "")
	want := "search/issues?q=is%3Apr+is%3Aopen+author%3A%40me&sort=updated&order=desc&per_page=50"
	if got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	got = SearchPath(QueryMyPRs, "2026-08-07")
	want = "search/issues?q=is%3Apr+is%3Aopen+author%3A%40me+updated%3A%3E%3D2026-08-07&sort=updated&order=desc&per_page=50"
	if got != want {
		t.Fatalf("with since: got %q\nwant %q", got, want)
	}
}

func TestSearchMapsItems(t *testing.T) {
	c := &fakeGetter{fill: func(response interface{}) {
		r := response.(*searchResponse)
		r.Items = []searchItem{{
			ID: 42, Number: 7, Title: "Fix login",
			HTMLURL:       "https://github.com/acme/web/pull/7",
			RepositoryURL: "https://api.github.com/repos/acme/web",
			Draft:         true,
			CreatedAt:     "2026-08-01T10:00:00Z",
			UpdatedAt:     "2026-08-10T10:00:00Z",
			User:          searchUser{Login: "amara"},
		}}
	}}
	prs, err := Search(c, QueryMyPRs, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(prs) != 1 {
		t.Fatalf("want 1 PR, got %d", len(prs))
	}
	pr := prs[0]
	if pr.Repo != "acme/web" || pr.Author != "amara" || !pr.IsDraft || pr.Number != 7 {
		t.Fatalf("bad mapping: %+v", pr)
	}
	if pr.CreatedAt.IsZero() || pr.UpdatedAt.IsZero() {
		t.Fatalf("timestamps not parsed: %+v", pr)
	}
}

func TestSearchSkipsMalformedItems(t *testing.T) {
	c := &fakeGetter{fill: func(response interface{}) {
		r := response.(*searchResponse)
		r.Items = []searchItem{
			{ID: 1, Number: 1, Title: "ok", HTMLURL: "u", RepositoryURL: "https://api.github.com/repos/a/b", CreatedAt: "2026-08-01T10:00:00Z", UpdatedAt: "2026-08-01T10:00:00Z", User: searchUser{Login: "x"}},
			{ID: 2, Number: 2, Title: "bad repo url", RepositoryURL: "nonsense"},
		}
	}}
	prs, err := Search(c, QueryMyPRs, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(prs) != 1 || prs[0].ID != 1 {
		t.Fatalf("want only the well-formed item, got %+v", prs)
	}
}

func TestIsMerged(t *testing.T) {
	c := &fakeGetter{fill: func(response interface{}) {
		r := response.(*pullResponse)
		r.Merged = true
	}}
	merged, err := IsMerged(c, "acme/web", 7)
	if err != nil {
		t.Fatal(err)
	}
	if !merged {
		t.Fatal("want merged=true")
	}
	if c.gotPath != "repos/acme/web/pulls/7" {
		t.Fatalf("path = %q", c.gotPath)
	}
}

func TestIsNotFound(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{&api.HTTPError{StatusCode: 404}, true},
		{&api.HTTPError{StatusCode: 500}, false},
		{errors.New("dial tcp: no route"), false},
	}
	for _, c := range cases {
		if got := IsNotFound(c.err); got != c.want {
			t.Fatalf("IsNotFound(%v) = %v, want %v", c.err, got, c.want)
		}
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		err  error
		want ErrKind
	}{
		{&api.HTTPError{StatusCode: 401}, ErrAuth},
		{&api.HTTPError{StatusCode: 403}, ErrRateLimit},
		{&api.HTTPError{StatusCode: 429}, ErrRateLimit},
		{&api.HTTPError{StatusCode: 500}, ErrNetwork},
		{errors.New("dial tcp: no route"), ErrNetwork},
	}
	for _, c := range cases {
		if got := Classify(c.err); got != c.want {
			t.Fatalf("Classify(%v) = %v, want %v", c.err, got, c.want)
		}
	}
}

func TestListFilesPathAndMapping(t *testing.T) {
	c := &fakeGetter{fill: func(response interface{}) {
		r := response.(*[]File)
		*r = []File{{Filename: "a/kustomization.yaml", Status: "modified", Patch: "@@\n+    newTag: x\n"}}
	}}
	files, err := ListFiles(c, "acme/web", 7)
	if err != nil {
		t.Fatal(err)
	}
	if c.gotPath != "repos/acme/web/pulls/7/files?per_page=100" {
		t.Fatalf("bad path: %q", c.gotPath)
	}
	if len(files) != 1 || files[0].Status != "modified" {
		t.Fatalf("bad mapping: %+v", files)
	}
}

func TestGetPRMapsHeadSHA(t *testing.T) {
	c := &fakeGetter{fill: func(response interface{}) {
		r := response.(*pullDetailResponse)
		r.Draft = true
		r.State = "open"
		r.Head.SHA = "a1b2c3d"
		r.ChangedFiles = 3
	}}
	d, err := GetPR(c, "acme/web", 7)
	if err != nil {
		t.Fatal(err)
	}
	if c.gotPath != "repos/acme/web/pulls/7" {
		t.Fatalf("bad path: %q", c.gotPath)
	}
	if d.HeadSHA != "a1b2c3d" || !d.IsDraft || d.State != "open" {
		t.Fatalf("bad mapping: %+v", d)
	}
	if d.ChangedFiles != 3 {
		t.Fatalf("bad ChangedFiles mapping: %+v", d)
	}
}

func TestCheckComplete(t *testing.T) {
	files := []File{{Filename: "a"}, {Filename: "b"}, {Filename: "c"}}
	if err := CheckComplete(files, 3); err != nil {
		t.Fatalf("expected nil for matching counts, got %v", err)
	}
	err := CheckComplete(files, 5)
	if err == nil {
		t.Fatal("expected error when files list is shorter than changed_files")
	}
	if !errors.Is(err, ErrTruncated) {
		t.Fatalf("expected error to wrap ErrTruncated, got %v", err)
	}
}

type fakePoster struct {
	gotPath string
	gotBody string
	err     error
}

func (f *fakePoster) Post(path string, body io.Reader, response interface{}) error {
	f.gotPath = path
	if body != nil {
		b, _ := io.ReadAll(body)
		f.gotBody = string(b)
	}
	return f.err
}

func TestApprovePinsCommitID(t *testing.T) {
	p := &fakePoster{}
	if err := Approve(p, "acme/web", 7, "a1b2c3d"); err != nil {
		t.Fatal(err)
	}
	if p.gotPath != "repos/acme/web/pulls/7/reviews" {
		t.Fatalf("bad path: %q", p.gotPath)
	}
	want := `{"event":"APPROVE","commit_id":"a1b2c3d"}`
	if strings.TrimSpace(p.gotBody) != want {
		t.Fatalf("got body %q\nwant %q", p.gotBody, want)
	}
}

func TestClassifyHTTPStatuses(t *testing.T) {
	if !IsUnprocessable(&api.HTTPError{StatusCode: 422}) {
		t.Fatal("422 should be unprocessable")
	}
	if !IsForbidden(&api.HTTPError{StatusCode: 403}) {
		t.Fatal("403 should be forbidden")
	}
	if IsUnprocessable(errors.New("boom")) || IsForbidden(errors.New("boom")) {
		t.Fatal("plain errors are neither")
	}
}
