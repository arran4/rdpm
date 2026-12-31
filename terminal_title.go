package rdpm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const selectorTitle = "RDPM — Projects"

type terminalTitle struct {
	out           io.Writer
	konsole       bool
	restoreFormat string
}

// openTerminalTitle uses the controlling terminal, not redirected stdout.
// Konsole has a separate local tab format; a literal format prevents a child
// setting OSC 0/2 from hiding the project name in the tab.
func openTerminalTitle() (terminalTitle, func()) {
	t := terminalTitle{out: io.Discard}
	term := os.Getenv("TERM")
	if term == "" || term == "dumb" || term == "linux" {
		return t, func() {}
	}
	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return t, func() {}
	}
	t.out = tty
	t.konsole = (os.Getenv("KONSOLE_VERSION") != "" || os.Getenv("KONSOLE_DBUS_SESSION") != "") &&
		os.Getenv("TMUX") == "" && os.Getenv("STY") == "" &&
		!strings.HasPrefix(term, "screen") && !strings.HasPrefix(term, "tmux")
	if t.konsole {
		t.restoreFormat = konsoleTabFormat()
	}
	// Xterm-compatible title stack: unsupported terminals ignore this.
	fmt.Fprint(t.out, "\x1b[22;0t")
	return t, func() {
		t.restore()
		_ = tty.Close()
	}
}

func (t terminalTitle) set(title string) {
	title = safe(title)
	fmt.Fprintf(t.out, "\x1b]0;%s\a", title)
	if t.konsole {
		// Konsole expands % placeholders in the format. A full-width
		// percent is literal even in project names such as "%d".
		fmt.Fprintf(t.out, "\x1b]30;%s\a", strings.ReplaceAll(title, "%", "％"))
	}
}

func (t terminalTitle) restore() {
	if t.konsole {
		fmt.Fprintf(t.out, "\x1b]30;%s\a", safe(t.restoreFormat))
	}
	fmt.Fprint(t.out, "\x1b[23;0t")
}

// konsoleTabFormat saves the existing session-local format without changing
// the profile. Fall back to Konsole's standard local format if D-Bus is not
// available (for example, an installation without a command-line D-Bus tool).
func konsoleTabFormat() string {
	const fallback = "%d : %n"
	service, session := os.Getenv("KONSOLE_DBUS_SERVICE"), os.Getenv("KONSOLE_DBUS_SESSION")
	if service == "" || session == "" {
		return fallback
	}
	ctx, cancel := context.WithTimeout(context.Background(), 750*time.Millisecond)
	defer cancel()
	const iface = "org.kde.konsole.Session"
	for _, bin := range []string{"qdbus6", "qdbus-qt6", "qdbus", "qdbus-qt5"} {
		if _, err := exec.LookPath(bin); err != nil {
			continue
		}
		if b, err := exec.CommandContext(ctx, bin, service, session, iface+".tabTitleFormat", "0").Output(); err == nil {
			return strings.TrimRight(string(b), "\r\n")
		}
	}
	if b, err := exec.CommandContext(ctx, "busctl", "--user", "--json=short", "call", service, session, iface, "tabTitleFormat", "i", "0").Output(); err == nil {
		var response struct {
			Type string   // busctl JSON signature
			Data []string // a single string return value
		}
		if json.Unmarshal(b, &response) == nil && response.Type == "s" && len(response.Data) == 1 {
			return response.Data[0]
		}
	}
	return fallback
}

func projectTitle(p Project, branch, state string) string {
	name := p.Name
	if name == "" {
		name = filepath.Base(p.Path)
	}
	if branch != "" {
		name += " [" + branch + "]"
	}
	return safe(name + " — " + state)
}

func agentTitle(agent string) string {
	switch agent {
	case "Codex resume", "Codex latest", "Codex resume by ID":
		return "Codex"
	case "Antigravity continue", "Antigravity continue by ID":
		return "Antigravity"
	default:
		return agent
	}
}

// activeTitleBranch describes the actual checkout, after Git preparation.
// Keep the common default branch out of short tab labels, and prefer the
// configured origin HEAD when it is available.
func activeTitleBranch(p Project) string {
	if p.Kind != "git" && p.Kind != "worktree" {
		return ""
	}
	branch, err := output(p.Path, "git", "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		if sha, err := output(p.Path, "git", "rev-parse", "--short", "HEAD"); err == nil {
			return "@" + sha
		}
		return ""
	}
	if origin, err := output(p.Path, "git", "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
		if branch == strings.TrimPrefix(origin, "origin/") {
			return ""
		}
	} else if branch == "main" || branch == "master" {
		return ""
	}
	return branch
}
