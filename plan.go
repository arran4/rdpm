package rdpm

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type Options struct {
	Fetch, Pull, Persist, GPU, YOLO bool
	FailFastGit                     bool
	Engine, Agent                   string
	SessionID                       string
}
type Step struct {
	Bin  string
	Args []string
}

func defaultOptions() Options {
	return Options{Fetch: true, Pull: true, Engine: "podman", Agent: "Ask me", YOLO: true}
}

func command(o Options) (Step, error) {
	if runtime, ok := agyUsageRuntime(o.Agent); ok {
		return agyUsageStep(runtime)
	}
	if o.Engine != "podman" && o.Engine != "docker" {
		return Step{}, fmt.Errorf("unknown engine")
	}
	s := Step{Bin: "run-dev-" + o.Engine + ".sh"}
	if o.Persist {
		s.Args = append(s.Args, "--persist-container")
	}
	if o.GPU {
		s.Args = append(s.Args, "--gpu")
	}
	switch o.Agent {
	case "Shell":
		// Keep the launcher's native default/current shell behavior.
	case "Shell sh":
		s.Args = append(s.Args, "--", "sh")
	case "Shell bash":
		s.Args = append(s.Args, "--", "bash")
	case "Shell zsh":
		s.Args = append(s.Args, "--", "zsh")
	case "Codex", "Codex resume", "Codex latest", "Codex resume by ID":
		s.Args = append(s.Args, "--", "codex")
		if o.YOLO {
			s.Args = append(s.Args, "--dangerously-bypass-approvals-and-sandbox")
		}
		if o.Agent != "Codex" {
			s.Args = append(s.Args, "resume")
		}
		if o.Agent == "Codex latest" {
			s.Args = append(s.Args, "--last")
		}
		if o.Agent == "Codex resume by ID" {
			id, err := sessionID(o.SessionID)
			if err != nil {
				return Step{}, err
			}
			s.Args = append(s.Args, id)
		}
	case "Antigravity", "Antigravity continue", "Antigravity continue by ID":
		s.Args = append(s.Args, "--", "agy")
		if o.YOLO {
			s.Args = append(s.Args, "--dangerously-skip-permissions")
		}
		if o.Agent == "Antigravity continue" {
			s.Args = append(s.Args, "--continue")
		} else if o.Agent == "Antigravity continue by ID" {
			id, err := sessionID(o.SessionID)
			if err != nil {
				return Step{}, fmt.Errorf("enter a valid Antigravity session UUID")
			}
			s.Args = append(s.Args, "--conversation="+id)
		}
	case "OpenCode server":
		s.Args = append(s.Args, "--opencode", "--local")
	default:
		return Step{}, fmt.Errorf("choose an agent")
	}
	return s, nil
}

// sessionID accepts UUID-shaped Codex session identifiers, not flags or commands.
func sessionID(input string) (string, error) {
	id := strings.TrimSpace(input)
	if len(id) == 36 {
		valid := true
		for i, c := range id {
			switch i {
			case 8, 13, 18, 23:
				valid = valid && c == '-'
			default:
				valid = valid && (c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F')
			}
		}
		if valid {
			return id, nil
		}
	}
	return "", fmt.Errorf("enter a valid Codex session UUID")
}

// yoloNote identifies selections for which RDPM cannot apply an override.
func yoloNote(o Options) string {
	if o.YOLO && o.Agent == "OpenCode server" {
		return "YOLO not applied: OpenCode server uses native permissions"
	}
	return ""
}

func gitSteps(p Project, b Branch, o Options) []Step {
	if p.Kind != "git" && p.Kind != "worktree" {
		return nil
	}
	var ss []Step
	if o.Fetch {
		ss = append(ss, Step{"git", []string{"fetch", "--all"}})
	}
	if b.Name != "" {
		a := []string{"switch", "--no-guess"}
		if b.Remote {
			a = append(a, "--track")
		}
		a = append(a, "--", b.Name)
		ss = append(ss, Step{"git", a})
	}
	return ss
}
func pullStep() Step {
	return Step{"git", []string{"-c", "merge.autostash=false", "pull", "--ff-only", "--no-rebase", "--no-autostash"}}
}

func run(dir string, s Step) error {
	fmt.Printf("\n$ %s %s\n", s.Bin, strings.Join(s.Args, " "))
	c := exec.Command(s.Bin, s.Args...)
	c.Dir = dir
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}

// gitSyncError handles optional startup synchronization, not explicit branch
// selection. Cancellation remains fatal even in best-effort mode.
func gitSyncError(operation string, err error, failFast bool) error {
	if err == nil {
		return nil
	}
	failure := fmt.Errorf("%s failed: %w", operation, err)
	if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == -1 {
		return failure
	}
	if failFast {
		return failure
	}
	fmt.Fprintf(os.Stderr, "Warning: %v; continuing launch.\n", failure)
	return nil
}

func execute(p Project, b Branch, o Options, onReady func()) error {
	if runtime, ok := agyUsageRuntime(o.Agent); ok {
		return executeAGYUsage(p.Path, runtime)
	}
	if p.Kind == "worktree" {
		return fmt.Errorf("linked worktree container mounts are not supported yet; choose the main checkout")
	}
	s, e := command(o)
	if e != nil {
		return e
	}
	if _, e = exec.LookPath(s.Bin); e != nil {
		return e
	}
	for _, g := range gitSteps(p, b, o) {
		if e = run(p.Path, g); e != nil {
			if g.Args[0] != "fetch" {
				// Never launch on a different branch from the one requested.
				return fmt.Errorf("%s failed: %w", g.Args[0], e)
			}
			if e = gitSyncError("fetch", e, o.FailFastGit); e != nil {
				return e
			}
		}
	}
	if p.Kind == "git" && o.Pull {
		if _, e = output(p.Path, "git", "rev-parse", "--verify", "@{upstream}"); e == nil {
			if e = gitSyncError("pull", run(p.Path, pullStep()), o.FailFastGit); e != nil {
				return e
			}
		} else {
			fmt.Println("No available upstream; skipping pull.")
		}
	}
	if note := yoloNote(o); note != "" {
		fmt.Fprintln(os.Stderr, note)
	}
	if onReady != nil {
		onReady()
	}
	return run(p.Path, s)
}
func inventory(engine string) (map[string]bool, string) {
	m := map[string]bool{}
	image := os.Getenv("DEV_IMAGE")
	if image == "" {
		image = "ghcr.io/arran4/dev-dotfiles-debian:latest"
	}
	s, e := output("", engine, "images", "--format", "{{.Repository}}:{{.Tag}}")
	status := "image unknown"
	if e == nil {
		status = "image missing"
		for _, l := range strings.Split(s, "\n") {
			if l == image || strings.TrimPrefix(l, "docker.io/") == image {
				status = "image cached"
			}
		}
	}
	s, e = output("", engine, "ps", "-a", "--format", "{{.Names}}")
	if e != nil {
		return nil, status
	}
	if e == nil {
		for _, l := range strings.Split(s, "\n") {
			m[l] = true
		}
	}
	return m, status
}
