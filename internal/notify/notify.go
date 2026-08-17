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
