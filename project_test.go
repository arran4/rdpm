package rdpm

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatalf("git %v: %v %s", args, e, b)
	}
}
func TestDiscovery(t *testing.T) {
	r := t.TempDir()
	for _, n := range []string{"repo", "workspace", "plain", ".hidden"} {
		if e := os.Mkdir(filepath.Join(r, n), 0755); e != nil {
			t.Fatal(e)
		}
	}
	git(t, filepath.Join(r, "repo"), "init", "-b", "main")
	if e := os.WriteFile(filepath.Join(r, "workspace", "go.work"), []byte("go 1.23\n"), 0644); e != nil {
		t.Fatal(e)
	}
	ps, e := discover(r)
	if e != nil || len(ps) != 3 {
		t.Fatalf("%v %v", ps, e)
	}
	if ps[1].Kind != "git" || ps[2].Kind != "workspace" {
		t.Fatal(ps)
	}
	if _, e = destination(r, "../escape"); e == nil {
		t.Fatal("accepted traversal")
	}
	if _, e = destination(r, "plain"); e == nil {
		t.Fatal("accepted existing path")
	}
	if _, e = destination(r, "new project"); e != nil {
		t.Fatal(e)
	}
	if !matches("go-subcommand main", "gosub main") || matches("go-subcommand", "foo") {
		t.Fatal("search")
	}
}
func TestGitStatusAndBranches(t *testing.T) {
	r := t.TempDir()
	origin := filepath.Join(r, "origin")
	git(t, r, "init", "--bare", "-b", "main", origin)
	p := filepath.Join(r, "checkout")
	git(t, r, "clone", origin, p)
	git(t, p, "config", "user.name", "test")
	git(t, p, "config", "user.email", "test@example.invalid")
	git(t, p, "commit", "--allow-empty", "-m", "first")
	git(t, p, "push", "-u", "origin", "main")
	git(t, p, "branch", "zzz")
	git(t, p, "commit", "--allow-empty", "-m", "ahead")
	pr := Project{p, "checkout", "git"}
	s := gitStatus(pr)
	if !strings.Contains(s, "origin/main +1 -0") || !strings.Contains(s, "clean") {
		t.Fatal(s)
	}
	bs, e := branches(pr)
	if e != nil {
		t.Fatal(e)
	}
	var labels []string
	for _, b := range bs {
		labels = append(labels, b.Label)
	}
	if !strings.Contains(strings.Join(labels, "\n"), "zzz [no upstream]") || !strings.Contains(strings.Join(labels, "\n"), "ahead 1") {
		t.Fatal(labels)
	}
	git(t, p, "switch", "--no-guess", "--", "zzz")
	git(t, p, "switch", "--no-guess", "--", "main")
	git(t, p, "branch", "-D", "zzz")
	git(t, p, "push", "origin", "main:refs/heads/feature")
	git(t, p, "fetch", "--all")
	git(t, p, "switch", "--no-guess", "--track", "--", "origin/feature")
	if !strings.Contains(gitStatus(pr), "origin/feature") {
		t.Fatal(gitStatus(pr))
	}
}
func TestPlan(t *testing.T) {
	o := Options{Fetch: true, Pull: true, Engine: "podman", Agent: "Codex resume"}
	s, e := command(o)
	if e != nil || !reflect.DeepEqual(s.Args, []string{"--", "codex", "resume"}) {
		t.Fatal(s, e)
	}
	steps := gitSteps(Project{Kind: "git"}, Branch{Name: "origin/task", Remote: true}, o)
	if len(steps) != 2 || !reflect.DeepEqual(steps[1].Args, []string{"switch", "--no-guess", "--track", "--", "origin/task"}) {
		t.Fatal(steps)
	}
	if len(gitSteps(Project{Kind: "workspace"}, Branch{}, o)) != 0 {
		t.Fatal("workspace must not mutate children")
	}
	o.Agent = "Ask me"
	if _, e = command(o); e == nil {
		t.Fatal("unresolved agent")
	}
}
func TestLaunchFailureStops(t *testing.T) {
	r := t.TempDir()
	bin := t.TempDir()
	marker := filepath.Join(r, "launched")
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("MARKER", marker)
	for name, body := range map[string]string{"git": "exit 7", "run-dev-podman.sh": "touch \"$MARKER\""} {
		if e := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0755); e != nil {
			t.Fatal(e)
		}
	}
	o := Options{Fetch: true, Engine: "podman", Agent: "Shell", FailFastGit: true}
	if e := execute(Project{Path: r, Kind: "git"}, Branch{}, o, nil); e == nil {
		t.Fatal("expected failure")
	}
	if _, e := os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("launcher called after failed fetch")
	}
	o.FailFastGit = false
	if e := execute(Project{Path: r, Kind: "git"}, Branch{Name: "missing"}, o, nil); e == nil || !strings.Contains(e.Error(), "switch failed") {
		t.Fatalf("branch switch must fail even in best-effort mode: %v", e)
	}
	if _, e := os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("launcher called after failed switch")
	}
	if e := execute(Project{Path: r, Kind: "git"}, Branch{}, o, nil); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(marker); e != nil {
		t.Fatal("best-effort fetch blocked launch:", e)
	}
	if e := os.Remove(marker); e != nil {
		t.Fatal(e)
	}
	if e := execute(Project{Path: r, Kind: "directory"}, Branch{}, o, nil); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(marker); e != nil {
		t.Fatal(e)
	}
}

func TestDivergentPullLaunchPolicy(t *testing.T) {
	r := t.TempDir()
	origin := filepath.Join(r, "origin")
	git(t, r, "init", "--bare", "-b", "main", origin)
	a := filepath.Join(r, "a")
	b := filepath.Join(r, "b")
	git(t, r, "clone", origin, a)
	git(t, a, "config", "user.name", "test")
	git(t, a, "config", "user.email", "test@example.invalid")
	git(t, a, "commit", "--allow-empty", "-m", "first")
	git(t, a, "push", "-u", "origin", "main")
	git(t, r, "clone", origin, b)
	git(t, b, "config", "user.name", "test")
	git(t, b, "config", "user.email", "test@example.invalid")
	git(t, b, "commit", "--allow-empty", "-m", "remote")
	git(t, b, "push")
	git(t, a, "commit", "--allow-empty", "-m", "local")
	bin := t.TempDir()
	marker := filepath.Join(r, "launched")
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("MARKER", marker)
	if e := os.WriteFile(filepath.Join(bin, "run-dev-podman.sh"), []byte("#!/bin/sh\ntouch \"$MARKER\"\n"), 0755); e != nil {
		t.Fatal(e)
	}
	o := Options{Fetch: true, Pull: true, Engine: "podman", Agent: "Shell", FailFastGit: true}
	p := Project{a, "a", "git"}
	if e := execute(p, Branch{}, o, nil); e == nil {
		t.Fatal("divergent pull should fail")
	}
	if _, e := os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("launched after divergent pull")
	}
	o.FailFastGit = false
	if err := execute(p, Branch{}, o, nil); err != nil {
		t.Fatalf("best-effort launch after divergent pull: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("launcher not called:", err)
	}
	if s := gitStatus(p); !strings.Contains(s, "+1 -1") {
		t.Fatal("divergence should be preserved:", s)
	}
}

// Git keeps the cached remote-tracking ref after a non-pruning fetch, even
// when the configured remote branch has been deleted after a PR merge.
func TestDeletedUpstreamLaunchPolicy(t *testing.T) {
	root := t.TempDir()
	remote := filepath.Join(root, "origin")
	git(t, root, "init", "--bare", "-b", "main", remote)
	checkout := filepath.Join(root, "checkout")
	git(t, root, "clone", remote, checkout)
	git(t, checkout, "config", "user.name", "test")
	git(t, checkout, "config", "user.email", "test@example.invalid")
	git(t, checkout, "config", "fetch.prune", "false")
	git(t, checkout, "commit", "--allow-empty", "-m", "initial")
	git(t, checkout, "push", "-u", "origin", "main")
	git(t, checkout, "switch", "-c", "feature")
	git(t, checkout, "push", "-u", "origin", "feature")
	git(t, remote, "update-ref", "-d", "refs/heads/feature")
	git(t, checkout, "rev-parse", "--verify", "@{upstream}")
	bin := t.TempDir()
	marker := filepath.Join(root, "launched")
	if err := os.WriteFile(filepath.Join(bin, "run-dev-podman.sh"), []byte("#!/bin/sh\nprintf '%s\\n' \"$(git branch --show-current)\" > \"$MARKER\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("MARKER", marker)
	p := Project{Path: checkout, Name: "checkout", Kind: "git"}
	o := defaultOptions()
	o.Agent = "Shell"
	if o.FailFastGit {
		t.Fatal("fail-fast enabled by default")
	}
	if err := execute(p, Branch{}, o, nil); err != nil {
		t.Fatalf("deleted upstream prevented launch: %v", err)
	}
	if got, err := os.ReadFile(marker); err != nil || string(got) != "feature\n" {
		t.Fatalf("expected launch on existing local branch, got %q: %v", got, err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	o.FailFastGit = true
	if err := execute(p, Branch{}, o, nil); err == nil || !strings.Contains(err.Error(), "pull failed") {
		t.Fatalf("expected strict pull failure, got %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("strict mode launched after failed pull")
	}
	if got, err := output(checkout, "git", "branch", "--show-current"); err != nil || strings.TrimSpace(got) != "feature" {
		t.Fatalf("local branch changed: %q, %v", got, err)
	}
}
