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
	SeenReviewRequestIDs []int64           `json:"seenReviewRequestIds"`
	OpenMyPRs            []PRRef           `json:"openMyPrs"`
	LastPollAt           time.Time         `json:"lastPollAt"`
	LastAuthErrorNotify  time.Time         `json:"lastAuthErrorNotify"`
	FirstRunDone         bool              `json:"firstRunDone"`
	PendingApprovals     []PendingApproval `json:"pendingApprovals"`
	Approved             []ApprovedRecord  `json:"approved"`
}

type PendingApproval struct {
	ID          int64     `json:"id"`
	Repo        string    `json:"repo"`
	Number      int       `json:"number"`
	HeadSHA     string    `json:"headSha"`
	FirstSeenAt time.Time `json:"firstSeenAt"`
}

type ApprovedRecord struct {
	ID      int64  `json:"id"`
	HeadSHA string `json:"headSha"`
}

type config struct {
	WindowDays        *int  `json:"windowDays"`
	AutoApprove       *bool `json:"autoApprove"`
	AutoApproveDryRun *bool `json:"autoApproveDryRun"`
}

type AutoApproveConfig struct {
	Enabled bool
	DryRun  bool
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

func loadConfig(configDir string) config {
	var c config
	b, err := os.ReadFile(filepath.Join(configDir, "config.json"))
	if err != nil {
		return c
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return config{}
	}
	return c
}

func saveConfig(configDir string, c config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(configDir, "config.json"), b)
}

func LoadWindowDays(configDir string) int {
	c := loadConfig(configDir)
	if c.WindowDays == nil {
		return 7
	}
	return *c.WindowDays
}

// SaveWindowDays rewrites only the window, leaving the auto-approve settings
// as they were. Read-modify-write, because these settings share one file.
func SaveWindowDays(configDir string, days int) error {
	c := loadConfig(configDir)
	c.WindowDays = &days
	return saveConfig(configDir, c)
}

func LoadAutoApprove(configDir string) AutoApproveConfig {
	c := loadConfig(configDir)
	var out AutoApproveConfig
	if c.AutoApprove != nil {
		out.Enabled = *c.AutoApprove
	}
	if c.AutoApproveDryRun != nil {
		out.DryRun = *c.AutoApproveDryRun
	}
	return out
}

func SaveAutoApprove(configDir string, a AutoApproveConfig) error {
	c := loadConfig(configDir)
	c.AutoApprove = &a.Enabled
	c.AutoApproveDryRun = &a.DryRun
	return saveConfig(configDir, c)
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
