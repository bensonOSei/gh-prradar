package main

import (
	"fmt"
	"io"
	"os"

	"github.com/bensonOSei/gh-prradar/internal/daemon"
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

func main() {
	os.Exit(dispatch(os.Args[1:], os.Stdout, os.Stderr))
}
