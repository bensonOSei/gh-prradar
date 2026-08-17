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
