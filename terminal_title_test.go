package rdpm

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestTerminalTitle(t *testing.T) {
	for _, konsole := range []bool{false, true} {
		var b bytes.Buffer
		title := terminalTitle{out: &b, konsole: konsole, restoreFormat: "%w : %n"}
		title.set(projectTitle(Project{Name: "sample%d\x1b\a\u009d"}, "feature", agentTitle("Codex resume by ID")))
		title.restore()
		want := "\x1b]0;sample%d    [feature] — Codex\a"
		if konsole {
			want += "\x1b]30;sample％d    [feature] — Codex\a\x1b]30;%w : %n\a"
		}
		want += "\x1b[23;0t"
		if b.String() != want {
			t.Errorf("Konsole=%t: got %q; want %q", konsole, b.String(), want)
		}
	}
}

func TestAgentTitle(t *testing.T) {
	for _, row := range agentRows {
		for _, mode := range row.modes {
			agent := mode.agent
			want := agent
			switch {
			case strings.HasPrefix(agent, "Codex"):
				want = "Codex"
			case strings.HasPrefix(agent, "Antigravity"):
				want = "Antigravity"
			}
			if got := agentTitle(agent); got != want {
				t.Errorf("%s: got %q, want %q", agent, got, want)
			}
		}
	}
}

func TestActiveTitleBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git unavailable")
	}
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid")
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, b)
		}
	}
	git("init", "-b", "main")
	git("commit", "--allow-empty", "-m", "initial")
	p := Project{Path: dir, Kind: "git"}
	if got := activeTitleBranch(p); got != "" {
		t.Fatalf("default branch: %q", got)
	}
	git("switch", "-c", "feature/title")
	if got := activeTitleBranch(p); got != "feature/title" {
		t.Fatalf("feature branch: %q", got)
	}
	git("update-ref", "refs/remotes/origin/feature/title", "HEAD")
	git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/feature/title")
	if got := activeTitleBranch(p); got != "" {
		t.Fatalf("origin default branch: %q", got)
	}
	git("switch", "--detach")
	if got := activeTitleBranch(p); !strings.HasPrefix(got, "@") {
		t.Fatalf("detached branch: %q", got)
	}
	if got := activeTitleBranch(Project{Path: dir, Kind: "directory"}); got != "" {
		t.Fatalf("non-Git project: %q", got)
	}
}
