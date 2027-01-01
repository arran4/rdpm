package rdpm

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const recentLimit = 3

// Store only confirmed launch choices. Session IDs belong to the native agent
// and must be entered again when reopening a By ID launch.
type recentLaunch struct {
	Options Options
	Path    string
	Branch  Branch
}

func recentFile() (string, error) {
	dir := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(dir) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "rdpm", "recent-launches.json"), nil
}

func loadRecent() ([]recentLaunch, error) {
	path, err := recentFile()
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var saved []recentLaunch
	if err := json.NewDecoder(io.LimitReader(f, 64<<10)).Decode(&saved); err != nil {
		return nil, err
	}
	var valid []recentLaunch
	for _, r := range saved {
		r.Options.SessionID = ""
		o := r.Options
		if o.Engine != "podman" && o.Engine != "docker" || o.Agent == "Ask me" {
			continue
		}
		for _, row := range agentRows {
			for _, mode := range row.modes {
				if mode.agent == o.Agent {
					valid = append(valid, r)
				}
			}
		}
		if len(valid) == recentLimit {
			break
		}
	}
	return valid, nil
}

func rememberRecent(recent []recentLaunch, p Project, b Branch, o Options) []recentLaunch {
	o.SessionID = ""
	r := recentLaunch{Options: o}
	if _, usage := agyUsageRuntime(o.Agent); !usage && b.Name != "" {
		r.Path, r.Branch = p.Path, b
	}
	out := []recentLaunch{r}
	for _, prior := range recent {
		if prior != r {
			out = append(out, prior)
		}
		if len(out) == recentLimit {
			break
		}
	}
	return out
}

func saveRecent(recent []recentLaunch) error {
	path, err := recentFile()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".recent-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := json.NewEncoder(f).Encode(recent); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func recentSummary(r recentLaunch) string {
	o := r.Options
	if runtime, ok := agyUsageRuntime(o.Agent); ok {
		return "agy usage · " + runtime + " · no Git or workspace"
	}
	yesNo := func(flag bool) string {
		if flag {
			return "on"
		}
		return "off"
	}
	return fmt.Sprintf("Fetch:%s Pull:%s Persist:%s GPU:%s YOLO:%s Strict:%s",
		yesNo(o.Fetch), yesNo(o.Pull), yesNo(o.Persist), yesNo(o.GPU), yesNo(o.YOLO), yesNo(o.FailFastGit))
}

func recentBranchSummary(r recentLaunch, projectPath string) string {
	if _, usage := agyUsageRuntime(r.Options.Agent); usage {
		return "No project branch"
	}
	if r.Branch.Name == "" || r.Path != projectPath {
		return "Branch: keep current"
	}
	return "Branch: " + strings.TrimSpace(r.Branch.Label)
}
