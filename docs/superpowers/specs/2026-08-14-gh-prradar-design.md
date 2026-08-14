# gh-prradar — Phase 1 Design

**Date:** 2026-08-14
**Status:** Approved
**Project:** GitHub CLI extension (`gh prradar`): terminal companion to the PR Radar Chrome extension. Lists open PRs authored by the user and PRs awaiting their review; a launchd-managed poller sends macOS desktop notifications for new review requests and merged PRs.

## Goals

- `gh prradar list` prints both PR lists in any terminal, instantly readable.
- Background notifications reach the user even when no browser or terminal is open: new review request (actionable), own PR merged (confirmation).
- Zero credential management: authentication comes from the user's existing `gh` login via go-gh.
- Survives reboots with no babysitting (launchd LaunchAgent).

## Non-goals (phase 1)

- TUI dashboard (`gh prradar dash` is phase 2, planned for bubbletea).
- Linux/Windows support.
- CI status, review decisions, comment counts.
- Notification actions beyond click-to-open.

## Decisions

| Decision | Choice | Rationale |
|---|---|---|
| Form | Daemon + notifications + list command; TUI deferred | Notifications need no attention; TUI is passive |
| Auth | go-gh (`api.DefaultRESTClient`) | Reuses `gh auth login`; no PAT handling |
| Language | Go, stdlib subcommand dispatch (no cobra) | Single binary, gh-extension native, bubbletea-ready for phase 2 |
| Platform | macOS only | User's machine; native launchd + Notification Center |
| Data source | REST Search API, 2 queries (`is:pr is:open author:@me` / `review-requested:@me`), `updated:>=` window | Proven in PR Radar |
| Polling | launchd LaunchAgent, `StartInterval` 120, `RunAtLoad` | Resilient, no long-lived process |
| Notifications | `terminal-notifier` when on PATH (click opens PR), `osascript display notification` fallback | Clickability when available, reliability always |
| State | `~/.local/state/prradar/state.json`, atomic write | Diff base for "new" detection |
| Config | `~/.config/prradar/config.json` (`windowDays`, default 7, 0 = no limit); `--window N` overrides and persists | Mirrors the Chrome extension's setting |
| Repo | `gh-prradar` (public later, `gh extension install bensonOSei/gh-prradar`) | gh extension naming requirement |

## Commands

```
gh prradar                       # = list
gh prradar list [--window N]     # two-section table
gh prradar poll [--window N]     # fetch → diff → notify → save state (used by launchd)
gh prradar daemon install        # write plist + launchctl bootstrap; idempotent
gh prradar daemon uninstall      # launchctl bootout + remove plist
gh prradar daemon status         # loaded? last poll time? last error?
```

## Architecture

```
list ─┐
      ├─→ internal/github: go-gh REST → search/issues ×2 → []PR
poll ─┘        │
               ├─ list → internal/render → ANSI table (NO_COLOR honored)
               └─ poll → internal/diff (vs internal/state) → internal/notify → state saved
daemon ─→ internal/daemon: plist template → ~/Library/LaunchAgents/com.benson.prradar.plist
```

### PR shape

```go
type PR struct {
    ID        int64
    Number    int
    Title     string
    URL       string
    Repo      string // owner/name
    Author    string
    CreatedAt time.Time
    UpdatedAt time.Time
    IsDraft   bool
}
```

### State shape (state.json)

```go
type State struct {
    SeenReviewRequestIDs []int64   `json:"seenReviewRequestIds"`
    OpenMyPRs            []PRRef   `json:"openMyPrs"` // {ID, Number, Repo, Title, URL}
    LastPollAt           time.Time `json:"lastPollAt"`
    LastAuthErrorNotify  time.Time `json:"lastAuthErrorNotify"`
    FirstRunDone         bool      `json:"firstRunDone"`
}
```

## Notification rules

1. **New review request**: current review-request ID not in `SeenReviewRequestIDs` → notify `Review requested — <author> on <repo>#<n>` with PR title as body; click opens URL (terminal-notifier only). IDs accumulate; prune IDs no longer present in current results.
2. **Own PR merged**: ID in `OpenMyPRs` missing from current author results → `GET /repos/{owner}/{repo}/pulls/{number}`; if `merged` → notify `Merged — <repo>#<n>` with title. Closed-unmerged or filtered-out-by-window: silent removal.
3. **First run** (`FirstRunDone == false`): seed state silently, zero notifications.
4. **Auth error (401)**: notify at most once per hour (`LastAuthErrorNotify`), message says `run: gh auth login`.
5. **Network/5xx/rate-limit**: never notify; append one line to `~/.local/state/prradar/poll.log`; keep previous state untouched.

## Rendering (`list`)

```
NEEDS MY REVIEW (2)
  wallet-be#482            Add rate limiting to the payments webhook handler   amara   4h
  fido-internal-tools#91   Fix flaky KYC selfie upload retry test              moses   2d

MY OPEN PRS (2)
  wallet-be#479        Migrate topup events consumer to the new SNS topic          6h
  payment-service#33   Spike: replace cron reconciliation with streaming   draft   1d
```

- Green dot/`●` for open, gray for draft, `draft` marker; headers bold; muted metadata via ANSI dim. All color suppressed when `NO_COLOR` is set or stdout is not a TTY.
- Empty: `All clear. Nothing waiting on you.`
- No `gh` auth: `Not logged in to GitHub. Run: gh auth login` (exit 1).

## Daemon

- Plist label `com.benson.prradar`; `ProgramArguments` = absolute path to the installed extension binary + `poll`; `StartInterval` 120; `RunAtLoad` true; stdout/err → `~/.local/state/prradar/launchd.log`.
- `install` resolves the binary path from `os.Executable()`, writes plist, `launchctl bootstrap gui/$UID <plist>`; idempotent (bootout first if loaded).
- `status` reports: plist present?, loaded (`launchctl print`)?, `LastPollAt`, tail of `poll.log`.

## Error handling summary

| Failure | list | poll |
|---|---|---|
| No gh auth | message + exit 1 | notify (1/hr max), exit 0 |
| Network/5xx | message + exit 1 | log line, keep state, exit 0 |
| Rate limit | message + exit 1 | log line, exit 0 |
| Malformed API item | skip item | skip item |

Poll always exits 0 so launchd never treats it as crashed.

## Testing

- `go test ./...` for: query building, search-item mapping, diff logic (new review requests, disappeared PRs, ID pruning), state round-trip + atomic write + first-run seeding, render output (golden strings, with and without color), plist generation, notification message formatting and osascript arg escaping.
- Manual: daemon install/status/uninstall, real notifications (terminal-notifier and fallback), click-to-open, auth-error path.

## Phase 2 candidates (recorded, not designed)

`gh prradar dash` (bubbletea TUI); Linux notify-send support; per-repo filters; gh-extension-precompile release workflow refinements.
