package main

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/bensonOSei/gh-prradar/internal/app"
	"github.com/bensonOSei/gh-prradar/internal/autoapprove"
	"github.com/bensonOSei/gh-prradar/internal/daemon"
	"github.com/bensonOSei/gh-prradar/internal/github"
	"github.com/bensonOSei/gh-prradar/internal/notify"
	"github.com/bensonOSei/gh-prradar/internal/render"
	"github.com/bensonOSei/gh-prradar/internal/state"
)

const usage = `gh prradar: your PRs and review requests, in the terminal

Usage:
  gh prradar [list] [--window N]   Show PRs needing your review and your open PRs
  gh prradar poll [--window N]     One poll: fetch, notify on changes, save state
  gh prradar daemon install        Install the launchd background poller
  gh prradar daemon uninstall      Remove the background poller
  gh prradar daemon status         Show poller status
  gh prradar autoapprove status    Show auto-approve settings and pending PRs
  gh prradar autoapprove enable    Approve gitops image-tag PRs automatically
  gh prradar autoapprove disable   Turn auto-approve off
  gh prradar autoapprove dry-run   Log what it would approve, without approving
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
	case "autoapprove":
		return cmdAutoApprove(rest, stdout, stderr)
	case "help", "--help", "-h":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", cmd, usage)
		return 1
	}
}

func defaultDeps(stderr io.Writer) (app.Deps, bool) {
	client, err := github.NewRESTClient()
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
		Poster:    client,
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

const autoApproveUsage = "usage: gh prradar autoapprove status|enable|disable|dry-run"

func cmdAutoApprove(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, autoApproveUsage)
		return 1
	}
	configDir, err := state.DefaultConfigDir()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	switch args[0] {
	case "enable":
		if err := state.SaveAutoApprove(configDir, state.AutoApproveConfig{Enabled: true}); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stdout, "Auto-approve is on for %s.\nOnly kustomization.yaml image tag changes qualify, including production overlays and any author's pull requests. Approval happens about a minute after the request.\n", autoapprove.Repo)
	case "disable":
		if err := state.SaveAutoApprove(configDir, state.AutoApproveConfig{}); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, "Auto-approve is off.")
	case "dry-run":
		if err := state.SaveAutoApprove(configDir, state.AutoApproveConfig{Enabled: true, DryRun: true}); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, "Auto-approve is in dry-run. Decisions are logged to poll.log and nothing is approved.")
	case "status":
		cfg := state.LoadAutoApprove(configDir)
		switch {
		case cfg.Enabled && cfg.DryRun:
			fmt.Fprintln(stdout, "Auto-approve: dry-run (logging only)")
		case cfg.Enabled:
			fmt.Fprintln(stdout, "Auto-approve: on")
		default:
			fmt.Fprintln(stdout, "Auto-approve: off")
		}
		fmt.Fprintf(stdout, "Repository: %s\n", autoapprove.Repo)
		stateDir, err := state.DefaultStateDir()
		if err != nil {
			fmt.Fprintf(stdout, "Pending: unknown, could not locate the state directory: %v\n", err)
			return 0
		}
		s, err := state.LoadState(stateDir)
		if err != nil {
			fmt.Fprintf(stdout, "Pending: unknown, could not read the state file: %v\n", err)
			return 0
		}
		fmt.Fprintf(stdout, "Pending: %d\n", len(s.PendingApprovals))
		for _, p := range s.PendingApprovals {
			fmt.Fprintf(stdout, "  %s#%d @%s since %s\n",
				p.Repo, p.Number, p.HeadSHA, p.FirstSeenAt.Format(time.RFC3339))
		}
	default:
		fmt.Fprintln(stderr, autoApproveUsage)
		return 1
	}
	return 0
}

func main() {
	os.Exit(dispatch(os.Args[1:], os.Stdout, os.Stderr))
}
