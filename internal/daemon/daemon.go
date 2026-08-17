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
