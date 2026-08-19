# gh-prradar

Your open GitHub PRs and incoming review requests, in the terminal, with macOS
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
    gh prradar autoapprove dry-run   # log what it would approve, approve nothing
    gh prradar autoapprove enable    # approve gitops image-tag PRs automatically
    gh prradar autoapprove status
    gh prradar autoapprove disable

Notifications: new review requests (click opens the PR when terminal-notifier
is installed) and your own PRs getting merged. First run seeds silently.

## Auto-approve

Off by default. When enabled, a review request on
`FidoMoney/engineering-team-gitops` is approved automatically about a minute
after it arrives, but only when the whole diff is image tags: every changed
file must be a modified `kustomization.yaml`, every changed line must be a
`newTag:` entry or a YAML comment, and there must be at least one real tag
change. Anything else waits for you. This includes production overlays, and it
applies to pull requests from any author, not just your own. Approval is
pinned to the exact commit that was checked, so a push during that minute
restarts the clock.

Start with `dry-run` and read `~/.local/state/prradar/poll.log` for a few days
before enabling it.

State: `~/.local/state/prradar/` · Config: `~/.config/prradar/config.json`
