# gh-prradar Phase 1 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A macOS `gh` CLI extension (`gh prradar`) that lists my open PRs and incoming review requests in the terminal, and a launchd-managed poller that sends desktop notifications for new review requests and merged PRs.

**Architecture:** Single Go binary. `list` renders two sections from GitHub's Search API (via go-gh, auth inherited from `gh`). `poll` fetches, diffs against `~/.local/state/prradar/state.json`, notifies (terminal-notifier, osascript fallback), saves state. `daemon install` writes a LaunchAgent plist that runs `gh prradar poll` every 2 minutes.

**Tech Stack:** Go 1.22+, `github.com/cli/go-gh/v2` (only external dep), stdlib testing.

**Spec:** `docs/superpowers/specs/2026-08-14-gh-prradar-design.md`

## Global Constraints

- Module path `github.com/bensonOSei/gh-prradar`; binary name `gh-prradar`.
- Only external dependency: `github.com/cli/go-gh/v2`. No cobra, no testify.
- Queries exactly: `is:pr is:open author:@me` and `is:pr is:open review-requested:@me`, with ` updated:>=YYYY-MM-DD` appended when windowDays > 0. Search path: `search/issues?q=<encoded>&sort=updated&order=desc&per_page=50`.
- State dir `~/.local/state/prradar/` (files `state.json`, `poll.log`); config `~/.config/prradar/config.json` (`{"windowDays": 7}`, 0 = no limit). All writes atomic (temp file + rename).
- `poll` ALWAYS exits 0. `list` exits 1 on failure with a human message.
- launchd plist label `com.benson.prradar`; ProgramArguments = [absolute path to `gh`, "prradar", "poll"] so gh injects auth (keyring tokens don't reach a directly-executed binary); `EnvironmentVariables` PATH = `/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin`; StartInterval 120; RunAtLoad true; logs to `~/.local/state/prradar/launchd.log`.
- First poll ever (`FirstRunDone == false`): seed state, send zero notifications.
- Auth-error notification at most once per hour. Network/rate-limit failures: log line only, state untouched.
- No emojis anywhere. Error copy for missing auth: `Not logged in to GitHub. Run: gh auth login`.
- Run `go test ./...` and `go build` before every commit. `gofmt`-clean.

## File Structure

```
gh-prradar/
├── go.mod / go.sum / .gitignore / README.md
├── main.go                      # subcommand dispatch only
├── internal/github/github.go    # PR type, queries, search client, merged check, error classification
├── internal/github/github_test.go
├── internal/state/state.go      # State + Config load/save, atomic writes, paths
├── internal/state/state_test.go
├── internal/diff/diff.go        # pure diff logic
├── internal/diff/diff_test.go
├── internal/render/render.go    # list output, FormatAge, colors
├── internal/render/render_test.go
├── internal/notify/notify.go    # notifier selection, message building, exec
├── internal/notify/notify_test.go
├── internal/daemon/daemon.go    # plist generation, install/uninstall/status
├── internal/daemon/daemon_test.go
└── internal/app/app.go          # List and Poll orchestration (interfaces for fakes)
    internal/app/app_test.go
```

---

### Task 1: Scaffold module and subcommand dispatch

**Files:**
- Create: `go.mod` (via `go mod init`), `main.go`, `.gitignore`
- Test: `main_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces: `dispatch(args []string, stdout, stderr io.Writer) int` in package main; later tasks fill the command bodies (each is a stub returning a "not implemented" error for now).

- [ ] **Step 1: Init module**

```bash
cd /Users/fido-benson/Projects/personals/gh-prradar
go mod init github.com/bensonOSei/gh-prradar
printf 'gh-prradar\n*.log\n' > .gitignore
```

- [ ] **Step 2: Write failing dispatch test**

`main_test.go`:

```go
package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestDispatchUnknownCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	code := dispatch([]string{"bogus"}, &out, &errOut)
	if code != 1 {
		t.Fatalf("want exit 1, got %d", code)
	}
	if !strings.Contains(errOut.String(), "unknown command") {
		t.Fatalf("stderr = %q, want unknown command message", errOut.String())
	}
}

func TestDispatchHelp(t *testing.T) {
	var out, errOut bytes.Buffer
	code := dispatch([]string{"help"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("want exit 0, got %d", code)
	}
	for _, cmd := range []string{"list", "poll", "daemon"} {
		if !strings.Contains(out.String(), cmd) {
			t.Fatalf("help output missing %q", cmd)
		}
	}
}
```

- [ ] **Step 3: Run tests, verify FAIL** — `go test ./...` fails: `dispatch` undefined.

- [ ] **Step 4: Implement `main.go`**

```go
package main

import (
	"fmt"
	"io"
	"os"
)

const usage = `gh prradar — your PRs and review requests, in the terminal

Usage:
  gh prradar [list] [--window N]   Show PRs needing your review and your open PRs
  gh prradar poll [--window N]     One poll: fetch, notify on changes, save state
  gh prradar daemon install        Install the launchd background poller
  gh prradar daemon uninstall      Remove the background poller
  gh prradar daemon status         Show poller status
  gh prradar help                  Show this help
`

func dispatch(args []string, stdout, stderr io.Writer) int {
	cmd := "list"
	rest := args
	if len(args) > 0 {
		cmd = args[0]
		rest = args[1:]
	}
	switch cmd {
	case "list":
		return cmdList(rest, stdout, stderr)
	case "poll":
		return cmdPoll(rest, stdout, stderr)
	case "daemon":
		return cmdDaemon(rest, stdout, stderr)
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", cmd, usage)
		return 1
	}
}

func cmdList(args []string, stdout, stderr io.Writer) int {
	fmt.Fprintln(stderr, "not implemented")
	return 1
}

func cmdPoll(args []string, stdout, stderr io.Writer) int {
	fmt.Fprintln(stderr, "not implemented")
	return 1
}

func cmdDaemon(args []string, stdout, stderr io.Writer) int {
	fmt.Fprintln(stderr, "not implemented")
	return 1
}

func main() {
	os.Exit(dispatch(os.Args[1:], os.Stdout, os.Stderr))
}
```

(The three `cmd*` stubs are replaced in Tasks 7-8; the plan text there contains their full bodies.)

- [ ] **Step 5: Run `go test ./...` (PASS) and `go build` (produces `gh-prradar`), then commit**

```bash
git add -A && git commit -m "chore: scaffold Go module with subcommand dispatch"
```

---

### Task 2: GitHub client (`internal/github`)

**Files:**
- Create: `internal/github/github.go`
- Test: `internal/github/github_test.go`

**Interfaces:**
- Consumes: `go-gh/v2/pkg/api` (added to go.mod here: `go get github.com/cli/go-gh/v2`).
- Produces:
  - `type PR struct { ID int64; Number int; Title string; URL string; Repo string; Author string; CreatedAt time.Time; UpdatedAt time.Time; IsDraft bool }`
  - `const QueryMyPRs = "is:pr is:open author:@me"` / `const QueryReviewRequests = "is:pr is:open review-requested:@me"`
  - `func SearchPath(query, since string) string` — since `""` omits the qualifier
  - `type Getter interface { Get(path string, response interface{}) error }`
  - `func Search(c Getter, query, since string) ([]PR, error)`
  - `func IsMerged(c Getter, repo string, number int) (bool, error)`
  - `type ErrKind int` with `ErrAuth`, `ErrRateLimit`, `ErrNetwork`; `func Classify(err error) ErrKind`
  - `func NewClient() (Getter, error)` — wraps `api.DefaultRESTClient()`

- [ ] **Step 1: Add dependency**

```bash
go get github.com/cli/go-gh/v2@latest
```

- [ ] **Step 2: Write failing tests**

`internal/github/github_test.go`:

```go
package github

import (
	"errors"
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
```

- [ ] **Step 3: Run tests, verify FAIL** (`go test ./internal/github/`)

- [ ] **Step 4: Implement `internal/github/github.go`**

```go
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
	QueryMyPRs           = "is:pr is:open author:@me"
	QueryReviewRequests  = "is:pr is:open review-requested:@me"
	repoURLPrefix        = "https://api.github.com/repos/"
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
	v := url.Values{}
	v.Set("q", q)
	v.Set("sort", "updated")
	v.Set("order", "desc")
	v.Set("per_page", "50")
	return "search/issues?" + v.Encode()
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

func NewClient() (Getter, error) {
	return api.DefaultRESTClient()
}
```

Note for the implementer: if `api.HTTPError`'s field is named differently in the installed go-gh version (check with `go doc github.com/cli/go-gh/v2/pkg/api.HTTPError`), adapt `Classify` and the test to the real field, and record the deviation in your report.

- [ ] **Step 5: Run tests (PASS), `go build`, commit**

```bash
git add -A && git commit -m "feat: GitHub search client with error classification"
```

---

### Task 3: State and config (`internal/state`)

**Files:**
- Create: `internal/state/state.go`
- Test: `internal/state/state_test.go`

**Interfaces:**
- Consumes: nothing internal.
- Produces:
  - `type PRRef struct { ID int64; Number int; Repo string; Title string; URL string }`
  - `type State struct { SeenReviewRequestIDs []int64; OpenMyPRs []PRRef; LastPollAt time.Time; LastAuthErrorNotify time.Time; FirstRunDone bool }` (JSON tags: `seenReviewRequestIds`, `openMyPrs`, `lastPollAt`, `lastAuthErrorNotify`, `firstRunDone`)
  - `func LoadState(dir string) (State, error)` — missing file → zero State, nil error
  - `func SaveState(dir string, s State) error` — atomic (temp + rename), creates dir 0755
  - `func LoadWindowDays(configDir string) int` — missing/corrupt file → 7; explicit 0 honored
  - `func SaveWindowDays(configDir string, days int) error` — atomic
  - `func DefaultStateDir() (string, error)` (`$HOME/.local/state/prradar`) / `func DefaultConfigDir() (string, error)` (`$HOME/.config/prradar`)
  - `func AppendLog(dir, line string) error` — appends timestamped line to `poll.log`

- [ ] **Step 1: Write failing tests**

`internal/state/state_test.go`:

```go
package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := State{
		SeenReviewRequestIDs: []int64{1, 2},
		OpenMyPRs:            []PRRef{{ID: 3, Number: 9, Repo: "a/b", Title: "t", URL: "u"}},
		LastPollAt:           time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC),
		FirstRunDone:         true,
	}
	if err := SaveState(dir, s); err != nil {
		t.Fatal(err)
	}
	got, err := LoadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.SeenReviewRequestIDs) != 2 || len(got.OpenMyPRs) != 1 || !got.FirstRunDone {
		t.Fatalf("round trip mismatch: %+v", got)
	}
	if !got.LastPollAt.Equal(s.LastPollAt) {
		t.Fatalf("time mismatch: %v", got.LastPollAt)
	}
}

func TestLoadStateMissingFile(t *testing.T) {
	got, err := LoadState(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got.FirstRunDone {
		t.Fatal("zero state expected")
	}
}

func TestSaveStateLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	if err := SaveState(dir, State{FirstRunDone: true}); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "state.json" {
		t.Fatalf("unexpected dir contents: %v", entries)
	}
}

func TestWindowDaysDefaultAndZero(t *testing.T) {
	dir := t.TempDir()
	if got := LoadWindowDays(dir); got != 7 {
		t.Fatalf("default = %d, want 7", got)
	}
	if err := SaveWindowDays(dir, 0); err != nil {
		t.Fatal(err)
	}
	if got := LoadWindowDays(dir); got != 0 {
		t.Fatalf("explicit zero = %d, want 0", got)
	}
	if err := SaveWindowDays(dir, 30); err != nil {
		t.Fatal(err)
	}
	if got := LoadWindowDays(dir); got != 30 {
		t.Fatalf("got %d, want 30", got)
	}
}

func TestAppendLog(t *testing.T) {
	dir := t.TempDir()
	if err := AppendLog(dir, "first"); err != nil {
		t.Fatal(err)
	}
	if err := AppendLog(dir, "second"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "poll.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !containsAll(string(b), "first", "second") {
		t.Fatalf("log = %q", b)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		found := false
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
```

- [ ] **Step 2: Run tests, verify FAIL**

- [ ] **Step 3: Implement `internal/state/state.go`**

```go
package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type PRRef struct {
	ID     int64  `json:"id"`
	Number int    `json:"number"`
	Repo   string `json:"repo"`
	Title  string `json:"title"`
	URL    string `json:"url"`
}

type State struct {
	SeenReviewRequestIDs []int64   `json:"seenReviewRequestIds"`
	OpenMyPRs            []PRRef   `json:"openMyPrs"`
	LastPollAt           time.Time `json:"lastPollAt"`
	LastAuthErrorNotify  time.Time `json:"lastAuthErrorNotify"`
	FirstRunDone         bool      `json:"firstRunDone"`
}

type config struct {
	WindowDays *int `json:"windowDays"`
}

func atomicWrite(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	return os.Rename(name, path)
}

func LoadState(dir string) (State, error) {
	var s State
	b, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return State{}, nil // corrupt state: start fresh rather than crash the poller
	}
	return s, nil
}

func SaveState(dir string, s State) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(dir, "state.json"), b)
}

func LoadWindowDays(configDir string) int {
	b, err := os.ReadFile(filepath.Join(configDir, "config.json"))
	if err != nil {
		return 7
	}
	var c config
	if err := json.Unmarshal(b, &c); err != nil || c.WindowDays == nil {
		return 7
	}
	return *c.WindowDays
}

func SaveWindowDays(configDir string, days int) error {
	b, err := json.MarshalIndent(config{WindowDays: &days}, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(configDir, "config.json"), b)
}

func DefaultStateDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state", "prradar"), nil
}

func DefaultConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "prradar"), nil
}

func AppendLog(dir, line string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "poll.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "%s %s\n", time.Now().UTC().Format(time.RFC3339), line)
	return err
}
```

- [ ] **Step 4: Run tests (PASS), commit**

```bash
git add -A && git commit -m "feat: state and config persistence with atomic writes"
```

---

### Task 4: Diff logic (`internal/diff`)

**Files:**
- Create: `internal/diff/diff.go`
- Test: `internal/diff/diff_test.go`

**Interfaces:**
- Consumes: `github.PR` (Task 2), `state.PRRef` (Task 3).
- Produces:
  - `func NewReviewRequests(seen []int64, current []github.PR) []github.PR` — current PRs whose ID is not in seen
  - `func UpdatedSeen(seen []int64, current []github.PR) []int64` — union of seen∩currentIDs plus new currentIDs (prunes IDs no longer present)
  - `func DisappearedMyPRs(prev []state.PRRef, current []github.PR) []state.PRRef` — prev refs whose ID is absent from current
  - `func ToRefs(prs []github.PR) []state.PRRef`

- [ ] **Step 1: Write failing tests**

`internal/diff/diff_test.go`:

```go
package diff

import (
	"testing"

	"github.com/bensonOSei/gh-prradar/internal/github"
	"github.com/bensonOSei/gh-prradar/internal/state"
)

func pr(id int64) github.PR { return github.PR{ID: id, Number: int(id), Repo: "a/b", Title: "t", URL: "u"} }

func TestNewReviewRequests(t *testing.T) {
	got := NewReviewRequests([]int64{1, 2}, []github.PR{pr(1), pr(3)})
	if len(got) != 1 || got[0].ID != 3 {
		t.Fatalf("got %+v, want only ID 3", got)
	}
}

func TestNewReviewRequestsEmptySeen(t *testing.T) {
	got := NewReviewRequests(nil, []github.PR{pr(1)})
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestUpdatedSeenPrunesAndAdds(t *testing.T) {
	got := UpdatedSeen([]int64{1, 2}, []github.PR{pr(2), pr(3)})
	want := map[int64]bool{2: true, 3: true}
	if len(got) != 2 || !want[got[0]] || !want[got[1]] {
		t.Fatalf("got %v, want {2,3}", got)
	}
}

func TestDisappearedMyPRs(t *testing.T) {
	prev := []state.PRRef{{ID: 1, Repo: "a/b", Number: 1}, {ID: 2, Repo: "a/b", Number: 2}}
	got := DisappearedMyPRs(prev, []github.PR{pr(2)})
	if len(got) != 1 || got[0].ID != 1 {
		t.Fatalf("got %+v, want only ID 1", got)
	}
}

func TestToRefs(t *testing.T) {
	refs := ToRefs([]github.PR{pr(5)})
	if len(refs) != 1 || refs[0].ID != 5 || refs[0].Repo != "a/b" {
		t.Fatalf("got %+v", refs)
	}
}
```

- [ ] **Step 2: Run tests, verify FAIL**

- [ ] **Step 3: Implement `internal/diff/diff.go`**

```go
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
```

(`UpdatedSeen` is simply the current ID list — that both prunes stale IDs and adds new ones; the parameter `seen` is kept for signature clarity and future use. If the reviewer flags the unused parameter, dropping it and updating call sites is acceptable.)

- [ ] **Step 4: Run tests (PASS), commit**

```bash
git add -A && git commit -m "feat: poll diff logic"
```

---

### Task 5: Rendering (`internal/render`)

**Files:**
- Create: `internal/render/render.go`
- Test: `internal/render/render_test.go`

**Interfaces:**
- Consumes: `github.PR`.
- Produces:
  - `func FormatAge(t, now time.Time) string` — `Nm` (<60m), `Nh` (<24h), `Nd`; floored; min `0m`
  - `func List(reviewRequests, myPRs []github.PR, now time.Time, color bool) string` — full list output; `color=false` → zero ANSI escapes
  - `func ShouldColor(isTTY bool) bool` — false when `NO_COLOR` env var set or not a TTY

- [ ] **Step 1: Write failing tests**

`internal/render/render_test.go`:

```go
package render

import (
	"strings"
	"testing"
	"time"

	"github.com/bensonOSei/gh-prradar/internal/github"
)

var now = time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)

func TestFormatAge(t *testing.T) {
	cases := []struct {
		at   time.Time
		want string
	}{
		{now.Add(-45 * time.Minute), "45m"},
		{now.Add(-9 * time.Hour), "9h"},
		{now.Add(-72 * time.Hour), "3d"},
		{now.Add(-60 * time.Minute), "1h"},
		{now.Add(-24 * time.Hour), "1d"},
		{now.Add(30 * time.Second), "0m"},
	}
	for _, c := range cases {
		if got := FormatAge(c.at, now); got != c.want {
			t.Fatalf("FormatAge(%v) = %q, want %q", c.at, got, c.want)
		}
	}
}

func sample() ([]github.PR, []github.PR) {
	rr := []github.PR{{ID: 1, Number: 482, Repo: "fidocredit/wallet-be", Title: "Add rate limiting", Author: "amara", CreatedAt: now.Add(-4 * time.Hour), URL: "u1"}}
	mine := []github.PR{{ID: 2, Number: 33, Repo: "bensonOSei/payment-service", Title: "Spike streaming", Author: "me", CreatedAt: now.Add(-26 * time.Hour), IsDraft: true, URL: "u2"}}
	return rr, mine
}

func TestListPlain(t *testing.T) {
	rr, mine := sample()
	out := List(rr, mine, now, false)
	for _, want := range []string{
		"NEEDS MY REVIEW (1)", "wallet-be#482", "Add rate limiting", "amara", "4h",
		"MY OPEN PRS (1)", "payment-service#33", "draft", "1d",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b[") {
		t.Fatal("plain output must contain no ANSI escapes")
	}
}

func TestListColorContainsANSI(t *testing.T) {
	rr, mine := sample()
	if !strings.Contains(List(rr, mine, now, true), "\x1b[") {
		t.Fatal("color output should contain ANSI escapes")
	}
}

func TestListEmpty(t *testing.T) {
	out := List(nil, nil, now, false)
	if !strings.Contains(out, "All clear. Nothing waiting on you.") {
		t.Fatalf("empty output = %q", out)
	}
}

func TestListOneSectionOnly(t *testing.T) {
	rr, _ := sample()
	out := List(rr, nil, now, false)
	if strings.Contains(out, "MY OPEN PRS") {
		t.Fatal("empty section should be omitted")
	}
}

func TestShouldColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	if ShouldColor(true) {
		t.Fatal("NO_COLOR must disable color")
	}
}
```

- [ ] **Step 2: Run tests, verify FAIL**

- [ ] **Step 3: Implement `internal/render/render.go`**

```go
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
```

- [ ] **Step 4: Run tests (PASS), commit**

```bash
git add -A && git commit -m "feat: terminal list rendering"
```

---

### Task 6: Notifications (`internal/notify`)

**Files:**
- Create: `internal/notify/notify.go`
- Test: `internal/notify/notify_test.go`

**Interfaces:**
- Consumes: nothing internal.
- Produces:
  - `type Notification struct { Title string; Body string; URL string }`
  - `func ReviewRequestNotification(author, repo string, number int, title string, url string) Notification` — Title `Review requested — <author> on <shortRepo>#<n>`... **correction: no em dashes anywhere.** Title format: `Review requested: <author> on <shortRepo>#<n>`, Body = PR title.
  - `func MergedNotification(repo string, number int, title string) Notification` — Title `Merged: <shortRepo>#<n>`, Body = PR title.
  - `func AuthErrorNotification() Notification` — Title `PR Radar cannot reach GitHub`, Body `Run: gh auth login`.
  - `func TerminalNotifierArgs(n Notification) []string` / `func OsascriptArgs(n Notification) []string` — pure, testable
  - `func Send(n Notification) error` — `exec.LookPath("terminal-notifier")` → use it, else osascript
  - `func escapeAppleScript(s string) string` — doubles `\` and `"`

- [ ] **Step 1: Write failing tests**

`internal/notify/notify_test.go`:

```go
package notify

import (
	"strings"
	"testing"
)

func TestReviewRequestNotification(t *testing.T) {
	n := ReviewRequestNotification("amara", "fidocredit/wallet-be", 482, "Add rate limiting", "https://x/pr")
	if n.Title != "Review requested: amara on wallet-be#482" {
		t.Fatalf("title = %q", n.Title)
	}
	if n.Body != "Add rate limiting" || n.URL != "https://x/pr" {
		t.Fatalf("bad notification: %+v", n)
	}
}

func TestMergedNotification(t *testing.T) {
	n := MergedNotification("bensonOSei/pr-radar", 12, "Redesign popup")
	if n.Title != "Merged: pr-radar#12" {
		t.Fatalf("title = %q", n.Title)
	}
}

func TestTerminalNotifierArgs(t *testing.T) {
	args := TerminalNotifierArgs(Notification{Title: "T", Body: "B", URL: "https://u"})
	joined := strings.Join(args, " ")
	for _, want := range []string{"-title T", "-message B", "-open https://u", "-group prradar"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args %v missing %q", args, want)
		}
	}
}

func TestTerminalNotifierArgsNoURL(t *testing.T) {
	joined := strings.Join(TerminalNotifierArgs(Notification{Title: "T", Body: "B"}), " ")
	if strings.Contains(joined, "-open") {
		t.Fatal("no -open flag expected without URL")
	}
}

func TestOsascriptArgsEscapes(t *testing.T) {
	args := OsascriptArgs(Notification{Title: `He said "hi"`, Body: `back\slash`})
	script := args[len(args)-1]
	if !strings.Contains(script, `He said \"hi\"`) {
		t.Fatalf("quotes not escaped: %q", script)
	}
	if !strings.Contains(script, `back\\slash`) {
		t.Fatalf("backslash not escaped: %q", script)
	}
	if args[0] != "-e" {
		t.Fatalf("args = %v", args)
	}
}
```

- [ ] **Step 2: Run tests, verify FAIL**

- [ ] **Step 3: Implement `internal/notify/notify.go`**

```go
package notify

import (
	"fmt"
	"os/exec"
	"strings"
)

type Notification struct {
	Title string
	Body  string
	URL   string
}

func shortRepo(full string) string {
	if i := strings.LastIndex(full, "/"); i >= 0 {
		return full[i+1:]
	}
	return full
}

func ReviewRequestNotification(author, repo string, number int, title, url string) Notification {
	return Notification{
		Title: fmt.Sprintf("Review requested: %s on %s#%d", author, shortRepo(repo), number),
		Body:  title,
		URL:   url,
	}
}

func MergedNotification(repo string, number int, title string) Notification {
	return Notification{
		Title: fmt.Sprintf("Merged: %s#%d", shortRepo(repo), number),
		Body:  title,
	}
}

func AuthErrorNotification() Notification {
	return Notification{
		Title: "PR Radar cannot reach GitHub",
		Body:  "Run: gh auth login",
	}
}

func TerminalNotifierArgs(n Notification) []string {
	args := []string{"-title", n.Title, "-message", n.Body, "-group", "prradar", "-sender", "com.apple.Terminal"}
	if n.URL != "" {
		args = append(args, "-open", n.URL)
	}
	return args
}

func escapeAppleScript(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `"`, `\"`)
}

func OsascriptArgs(n Notification) []string {
	script := fmt.Sprintf(`display notification "%s" with title "%s"`,
		escapeAppleScript(n.Body), escapeAppleScript(n.Title))
	return []string{"-e", script}
}

func Send(n Notification) error {
	if path, err := exec.LookPath("terminal-notifier"); err == nil {
		return exec.Command(path, TerminalNotifierArgs(n)...).Run()
	}
	return exec.Command("/usr/bin/osascript", OsascriptArgs(n)...).Run()
}
```

- [ ] **Step 4: Run tests (PASS), commit**

```bash
git add -A && git commit -m "feat: macOS notifications with terminal-notifier and osascript fallback"
```

---

### Task 7: Daemon management (`internal/daemon`) + `cmdDaemon`

**Files:**
- Create: `internal/daemon/daemon.go`
- Modify: `main.go` (replace `cmdDaemon` stub)
- Test: `internal/daemon/daemon_test.go`

**Interfaces:**
- Consumes: `state.DefaultStateDir` (Task 3).
- Produces:
  - `func Plist(ghPath, logPath string) string` — full plist XML
  - `func PlistPath() (string, error)` — `$HOME/Library/LaunchAgents/com.benson.prradar.plist`
  - `func Install(stdout io.Writer) error` — LookPath("gh"), write plist, `launchctl bootout` (ignore error), `launchctl bootstrap gui/<uid> <plist>`
  - `func Uninstall(stdout io.Writer) error` — bootout + remove plist (missing file OK)
  - `func Status(stdout io.Writer) error` — plist exists?, `launchctl print gui/<uid>/com.benson.prradar` loaded?, LastPollAt from state, last 5 lines of poll.log

- [ ] **Step 1: Write failing tests (plist generation only — launchctl calls are manual-verify)**

`internal/daemon/daemon_test.go`:

```go
package daemon

import (
	"strings"
	"testing"
)

func TestPlist(t *testing.T) {
	p := Plist("/opt/homebrew/bin/gh", "/Users/x/.local/state/prradar/launchd.log")
	for _, want := range []string{
		"<key>Label</key>",
		"<string>com.benson.prradar</string>",
		"<string>/opt/homebrew/bin/gh</string>",
		"<string>prradar</string>",
		"<string>poll</string>",
		"<key>StartInterval</key>",
		"<integer>120</integer>",
		"<key>RunAtLoad</key>",
		"<string>/Users/x/.local/state/prradar/launchd.log</string>",
		"<key>PATH</key>",
		"/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin",
	} {
		if !strings.Contains(p, want) {
			t.Fatalf("plist missing %q:\n%s", want, p)
		}
	}
}
```

- [ ] **Step 2: Run tests, verify FAIL**

- [ ] **Step 3: Implement `internal/daemon/daemon.go`**

```go
package daemon

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/bensonOSei/gh-prradar/internal/state"
)

const label = "com.benson.prradar"

func Plist(ghPath, logPath string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>prradar</string>
    <string>poll</string>
  </array>
  <key>EnvironmentVariables</key>
  <dict>
    <key>PATH</key>
    <string>/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin</string>
  </dict>
  <key>StartInterval</key>
  <integer>120</integer>
  <key>RunAtLoad</key>
  <true/>
  <key>StandardOutPath</key>
  <string>%s</string>
  <key>StandardErrorPath</key>
  <string>%s</string>
</dict>
</plist>
`, label, ghPath, logPath, logPath)
}

func PlistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", label+".plist"), nil
}

func domainTarget() string {
	return fmt.Sprintf("gui/%d", os.Getuid())
}

func Install(stdout io.Writer) error {
	ghPath, err := exec.LookPath("gh")
	if err != nil {
		return fmt.Errorf("gh not found on PATH: %w", err)
	}
	stateDir, err := state.DefaultStateDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return err
	}
	plistPath, err := PlistPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		return err
	}
	logPath := filepath.Join(stateDir, "launchd.log")
	if err := os.WriteFile(plistPath, []byte(Plist(ghPath, logPath)), 0o644); err != nil {
		return err
	}
	// Idempotent: unload any previous copy first; error is fine if not loaded.
	_ = exec.Command("launchctl", "bootout", domainTarget()+"/"+label).Run()
	if out, err := exec.Command("launchctl", "bootstrap", domainTarget(), plistPath).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl bootstrap failed: %v: %s", err, out)
	}
	fmt.Fprintf(stdout, "Installed. Polling every 2 minutes via %s\n", plistPath)
	return nil
}

func Uninstall(stdout io.Writer) error {
	plistPath, err := PlistPath()
	if err != nil {
		return err
	}
	_ = exec.Command("launchctl", "bootout", domainTarget()+"/"+label).Run()
	if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	fmt.Fprintln(stdout, "Uninstalled.")
	return nil
}

func Status(stdout io.Writer) error {
	plistPath, err := PlistPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(plistPath); os.IsNotExist(err) {
		fmt.Fprintln(stdout, "Not installed. Run: gh prradar daemon install")
		return nil
	}
	loaded := exec.Command("launchctl", "print", domainTarget()+"/"+label).Run() == nil
	fmt.Fprintf(stdout, "Plist: %s\nLoaded: %v\n", plistPath, loaded)
	stateDir, err := state.DefaultStateDir()
	if err == nil {
		if s, err := state.LoadState(stateDir); err == nil && !s.LastPollAt.IsZero() {
			fmt.Fprintf(stdout, "Last poll: %s\n", s.LastPollAt.Local().Format("2006-01-02 15:04:05"))
		}
		if b, err := os.ReadFile(filepath.Join(stateDir, "poll.log")); err == nil {
			lines := strings.Split(strings.TrimSpace(string(b)), "\n")
			if len(lines) > 5 {
				lines = lines[len(lines)-5:]
			}
			fmt.Fprintf(stdout, "Recent log:\n  %s\n", strings.Join(lines, "\n  "))
		}
	}
	return nil
}
```

- [ ] **Step 4: Replace `cmdDaemon` in `main.go`**

```go
func cmdDaemon(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: gh prradar daemon install|uninstall|status")
		return 1
	}
	var err error
	switch args[0] {
	case "install":
		err = daemon.Install(stdout)
	case "uninstall":
		err = daemon.Uninstall(stdout)
	case "status":
		err = daemon.Status(stdout)
	default:
		fmt.Fprintln(stderr, "usage: gh prradar daemon install|uninstall|status")
		return 1
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
```

Add `"github.com/bensonOSei/gh-prradar/internal/daemon"` to main.go imports.

- [ ] **Step 5: Run tests (PASS), `go build`, commit**

```bash
git add -A && git commit -m "feat: launchd daemon management"
```

---

### Task 8: Poll and list orchestration (`internal/app`) + wire `cmdList`/`cmdPoll`

**Files:**
- Create: `internal/app/app.go`
- Modify: `main.go` (replace `cmdList` and `cmdPoll` stubs)
- Test: `internal/app/app_test.go`

**Interfaces:**
- Consumes: everything above.
- Produces:
  - `type Deps struct { Client github.Getter; Notify func(notify.Notification) error; Now func() time.Time; StateDir string; ConfigDir string }`
  - `func SinceDate(now time.Time, windowDays int) string` — `""` when windowDays <= 0, else `now.AddDate(0,0,-windowDays).UTC().Format("2006-01-02")`
  - `func FetchBoth(c github.Getter, since string) (rr []github.PR, mine []github.PR, err error)`
  - `func Poll(d Deps, windowDays int) error` — full poll per spec rules; never returns error for network/rate-limit (logs instead); returns error only for unrecoverable local failures (state write)
  - `func ResolveWindow(args []string, configDir string) (int, error)` — parses `--window N`; when the flag is present, persists via `state.SaveWindowDays`; otherwise `state.LoadWindowDays`

- [ ] **Step 1: Write failing tests**

`internal/app/app_test.go`:

```go
package app

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/bensonOSei/gh-prradar/internal/github"
	"github.com/bensonOSei/gh-prradar/internal/notify"
	"github.com/bensonOSei/gh-prradar/internal/state"
)

var now = time.Date(2026, 8, 14, 12, 0, 0, 0, time.UTC)

type fakeClient struct {
	responses map[string]func(interface{})
	err       error
}

func (f *fakeClient) Get(path string, response interface{}) error {
	if f.err != nil {
		return f.err
	}
	for prefix, fill := range f.responses {
		if strings.HasPrefix(path, prefix) {
			fill(response)
			return nil
		}
	}
	return nil
}

// searchFill builds a responder for search paths; requires exported test hook:
// github package exposes nothing extra — we fill via the concrete response type
// by matching on the query substring in the path.
func deps(t *testing.T, c github.Getter) (Deps, *[]notify.Notification) {
	t.Helper()
	var sent []notify.Notification
	return Deps{
		Client:    c,
		Notify:    func(n notify.Notification) error { sent = append(sent, n); return nil },
		Now:       func() time.Time { return now },
		StateDir:  t.TempDir(),
		ConfigDir: t.TempDir(),
	}, &sent
}

func TestSinceDate(t *testing.T) {
	if got := SinceDate(now, 7); got != "2026-08-07" {
		t.Fatalf("got %q", got)
	}
	if got := SinceDate(now, 0); got != "" {
		t.Fatalf("windowDays 0 should mean no since, got %q", got)
	}
}

func TestPollFirstRunSeedsSilently(t *testing.T) {
	c := &fakeClient{responses: map[string]func(interface{}){}} // empty results
	d, sent := deps(t, c)
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 0 {
		t.Fatalf("first run must not notify, sent %+v", *sent)
	}
	s, _ := state.LoadState(d.StateDir)
	if !s.FirstRunDone {
		t.Fatal("FirstRunDone should be set")
	}
	if !s.LastPollAt.Equal(now) {
		t.Fatalf("LastPollAt = %v", s.LastPollAt)
	}
}

func TestPollNotifiesNewReviewRequest(t *testing.T) {
	d, sent := deps(t, searchClient(nil, nil))
	// Seed: first run done, nothing seen.
	if err := state.SaveState(d.StateDir, state.State{FirstRunDone: true}); err != nil {
		t.Fatal(err)
	}
	d.Client = searchClient([]github.PR{{ID: 9, Number: 5, Repo: "a/b", Title: "Review me", Author: "amara", URL: "https://u"}}, nil)
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 || !strings.Contains((*sent)[0].Title, "Review requested") {
		t.Fatalf("sent = %+v", *sent)
	}
	// Second poll with same data: no repeat notification.
	*sent = nil
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 0 {
		t.Fatalf("repeat poll must not re-notify, sent %+v", *sent)
	}
}

func TestPollNotifiesMergedPR(t *testing.T) {
	d, sent := deps(t, nil)
	if err := state.SaveState(d.StateDir, state.State{
		FirstRunDone: true,
		OpenMyPRs:    []state.PRRef{{ID: 7, Number: 3, Repo: "a/b", Title: "Ship it", URL: "u"}},
	}); err != nil {
		t.Fatal(err)
	}
	c := searchClient(nil, nil) // PR 7 no longer in results
	c.merged = map[string]bool{"repos/a/b/pulls/3": true}
	d.Client = c
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 || !strings.Contains((*sent)[0].Title, "Merged: b#3") {
		t.Fatalf("sent = %+v", *sent)
	}
}

func TestPollClosedUnmergedIsSilent(t *testing.T) {
	d, sent := deps(t, nil)
	_ = state.SaveState(d.StateDir, state.State{
		FirstRunDone: true,
		OpenMyPRs:    []state.PRRef{{ID: 7, Number: 3, Repo: "a/b", Title: "t", URL: "u"}},
	})
	c := searchClient(nil, nil)
	c.merged = map[string]bool{"repos/a/b/pulls/3": false}
	d.Client = c
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 0 {
		t.Fatalf("closed-unmerged must be silent, sent %+v", *sent)
	}
}

func TestPollAuthErrorThrottled(t *testing.T) {
	d, sent := deps(t, &fakeClient{err: &api.HTTPError{StatusCode: 401}})
	_ = state.SaveState(d.StateDir, state.State{FirstRunDone: true})
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 {
		t.Fatalf("want 1 auth notification, got %+v", *sent)
	}
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 {
		t.Fatalf("second auth error within an hour must not notify again, got %d", len(*sent))
	}
}

func TestPollNetworkErrorSilentAndStatePreserved(t *testing.T) {
	d, sent := deps(t, &fakeClient{err: errors.New("dial tcp")})
	seed := state.State{FirstRunDone: true, SeenReviewRequestIDs: []int64{1}}
	_ = state.SaveState(d.StateDir, seed)
	if err := Poll(d, 7); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 0 {
		t.Fatalf("network error must not notify, got %+v", *sent)
	}
	s, _ := state.LoadState(d.StateDir)
	if len(s.SeenReviewRequestIDs) != 1 {
		t.Fatalf("state must be preserved, got %+v", s)
	}
}

// searchClient returns a fake whose search responses contain the given PRs.
type stubClient struct {
	rr, mine []github.PR
	merged   map[string]bool
}

func searchClient(rr, mine []github.PR) *stubClient {
	return &stubClient{rr: rr, mine: mine}
}

func (s *stubClient) Get(path string, response interface{}) error {
	if v, ok := s.merged[path]; ok {
		// pullResponse is unexported in github pkg; fill via JSON round trip below.
		fillJSON(response, map[string]interface{}{"merged": v})
		return nil
	}
	if strings.Contains(path, "review-requested") {
		fillJSON(response, searchJSON(s.rr))
		return nil
	}
	if strings.Contains(path, "author") {
		fillJSON(response, searchJSON(s.mine))
		return nil
	}
	return nil
}
```

Plus these two helpers at the bottom of the test file (they let the fakes fill unexported response structs through JSON, keeping `github`'s internals private):

```go
func fillJSON(target interface{}, value interface{}) {
	b, _ := json.Marshal(value)
	_ = json.Unmarshal(b, target)
}

func searchJSON(prs []github.PR) map[string]interface{} {
	items := make([]map[string]interface{}, 0, len(prs))
	for _, pr := range prs {
		items = append(items, map[string]interface{}{
			"id": pr.ID, "number": pr.Number, "title": pr.Title,
			"html_url":       pr.URL,
			"repository_url": "https://api.github.com/repos/" + pr.Repo,
			"draft":          pr.IsDraft,
			"created_at":     "2026-08-14T08:00:00Z",
			"updated_at":     "2026-08-14T08:00:00Z",
			"user":           map[string]interface{}{"login": pr.Author},
		})
	}
	return map[string]interface{}{"items": items}
}
```

(Add `"encoding/json"` to the test imports.)

- [ ] **Step 2: Run tests, verify FAIL**

- [ ] **Step 3: Implement `internal/app/app.go`**

```go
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

	if prev.FirstRunDone {
		for _, pr := range diff.NewReviewRequests(prev.SeenReviewRequestIDs, rr) {
			_ = d.Notify(notify.ReviewRequestNotification(pr.Author, pr.Repo, pr.Number, pr.Title, pr.URL))
		}
		for _, ref := range diff.DisappearedMyPRs(prev.OpenMyPRs, mine) {
			merged, err := github.IsMerged(d.Client, ref.Repo, ref.Number)
			if err != nil {
				_ = state.AppendLog(d.StateDir, fmt.Sprintf("merged check failed for %s#%d: %v", ref.Repo, ref.Number, err))
				continue
			}
			if merged {
				_ = d.Notify(notify.MergedNotification(ref.Repo, ref.Number, ref.Title))
			}
		}
	}

	next := state.State{
		SeenReviewRequestIDs: diff.UpdatedSeen(prev.SeenReviewRequestIDs, rr),
		OpenMyPRs:            diff.ToRefs(mine),
		LastPollAt:           now,
		LastAuthErrorNotify:  prev.LastAuthErrorNotify,
		FirstRunDone:         true,
	}
	return state.SaveState(d.StateDir, next)
}
```

- [ ] **Step 4: Wire `cmdList` and `cmdPoll` in `main.go`**

```go
func defaultDeps(stderr io.Writer) (app.Deps, bool) {
	client, err := github.NewClient()
	if err != nil {
		fmt.Fprintln(stderr, "Not logged in to GitHub. Run: gh auth login")
		return app.Deps{}, false
	}
	stateDir, err := state.DefaultStateDir()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return app.Deps{}, false
	}
	configDir, err := state.DefaultConfigDir()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return app.Deps{}, false
	}
	return app.Deps{
		Client:    client,
		Notify:    notify.Send,
		Now:       time.Now,
		StateDir:  stateDir,
		ConfigDir: configDir,
	}, true
}

func cmdList(args []string, stdout, stderr io.Writer) int {
	d, ok := defaultDeps(stderr)
	if !ok {
		return 1
	}
	window, err := app.ResolveWindow(args, d.ConfigDir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	isTTY := false
	if f, ok := stdout.(*os.File); ok {
		if fi, err := f.Stat(); err == nil {
			isTTY = fi.Mode()&os.ModeCharDevice != 0
		}
	}
	if err := app.List(d, window, render.ShouldColor(isTTY), stdout); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func cmdPoll(args []string, stdout, stderr io.Writer) int {
	d, ok := defaultDeps(stderr)
	if !ok {
		return 0 // poll never fails loudly; launchd must not see crashes
	}
	window, err := app.ResolveWindow(args, d.ConfigDir)
	if err != nil {
		window = 7
	}
	if err := app.Poll(d, window); err != nil {
		_ = state.AppendLog(d.StateDir, fmt.Sprintf("poll error: %v", err))
	}
	return 0
}
```

Add imports to main.go: `"os"`, `"time"`, and the `internal/app`, `internal/github`, `internal/notify`, `internal/render`, `internal/state` packages.

- [ ] **Step 5: Run full suite + build (PASS), commit**

```bash
go test ./... && go build && gofmt -l . && git add -A && git commit -m "feat: poll and list orchestration"
```

(`gofmt -l .` must print nothing.)

---

### Task 9: README + local install + manual E2E handoff

**Files:**
- Create: `README.md`

**Interfaces:** consumes everything; produces docs + verified local install.

- [ ] **Step 1: Build and install locally as a gh extension**

```bash
go build && gh extension install .
gh prradar help
```

Expected: help text prints. (If `gh extension install .` complains the extension is already installed, `gh extension remove prradar` first.)

- [ ] **Step 2: Write `README.md`**

```markdown
# gh-prradar

Your open GitHub PRs and incoming review requests, in the terminal — with macOS
desktop notifications when a new review request lands or your PR gets merged.

Terminal companion to the [PR Radar Chrome extension](https://github.com/bensonOSei/pr-radar).

## Install

Requires `gh` (logged in) and Go.

    git clone https://github.com/bensonOSei/gh-prradar && cd gh-prradar
    go build && gh extension install .

Optional, for clickable notifications: `brew install terminal-notifier`
(without it, notifications fall back to plain osascript banners).

## Use

    gh prradar                   # list PRs needing your review + your open PRs
    gh prradar list --window 14  # change the activity window (0 = no limit; persists)
    gh prradar daemon install    # background poller: notifications every 2 minutes
    gh prradar daemon status
    gh prradar daemon uninstall

Notifications: new review requests (click opens the PR when terminal-notifier
is installed) and your own PRs getting merged. First run seeds silently.

State: `~/.local/state/prradar/` · Config: `~/.config/prradar/config.json`
```

- [ ] **Step 3: Final verification and commit**

```bash
go test ./... && go build && git add -A && git commit -m "docs: README and local extension install"
```

- [ ] **Step 4: Manual E2E checklist (human-only — hand to the user, do not attempt)**

1. `gh prradar` shows real PRs with correct sections and ages.
2. `gh prradar daemon install` → `daemon status` shows Loaded: true and a recent poll.
3. Reset one review-request ID out of `~/.local/state/prradar/state.json` (or ask a teammate for a review) → within 2 minutes a notification appears; clicking opens the PR (terminal-notifier installed).
4. Merge one of your PRs → "Merged:" notification within ~2 minutes.
5. `gh prradar daemon uninstall` → status reports not installed.
```
