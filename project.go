package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Project struct{ Path, Name, Kind string }

func kind(path string) string {
	if i, e := os.Stat(filepath.Join(path, ".git")); e == nil {
		if i.IsDir() {
			return "git"
		}
		return "worktree"
	}
	if _, e := os.Stat(filepath.Join(path, "go.work")); e == nil {
		return "workspace"
	}
	return "directory"
}
func discover(root string) ([]Project, error) {
	es, e := os.ReadDir(root)
	if e != nil {
		return nil, e
	}
	var ps []Project
	for _, x := range es {
		if strings.HasPrefix(x.Name(), ".") {
			continue
		}
		p := filepath.Join(root, x.Name())
		i, e := os.Stat(p)
		if e == nil && i.IsDir() {
			ps = append(ps, Project{p, x.Name(), kind(p)})
		}
	}
	return ps, nil
}
func output(dir, bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, bin, args...)
	c.Dir = dir
	b, e := c.Output()
	return strings.TrimRight(string(b), "\r\n"), e
}
func gitStatus(p Project) string {
	if p.Kind != "git" && p.Kind != "worktree" {
		if p.Kind == "workspace" {
			ps, _ := discover(p.Path)
			n := 0
			for _, q := range ps {
				if q.Kind == "git" || q.Kind == "worktree" {
					n++
				}
			}
			return fmt.Sprintf("go.work · %d child repos", n)
		}
		return "no Git"
	}
	s, e := output(p.Path, "git", "--no-optional-locks", "status", "--porcelain=v2", "--branch", "--untracked-files=normal")
	if e != nil {
		return "Git status unavailable"
	}
	var head, up, ab string
	changes := 0
	for _, l := range strings.Split(s, "\n") {
		switch {
		case strings.HasPrefix(l, "# branch.head "):
			head = strings.TrimPrefix(l, "# branch.head ")
		case strings.HasPrefix(l, "# branch.upstream "):
			up = strings.TrimPrefix(l, "# branch.upstream ")
		case strings.HasPrefix(l, "# branch.ab "):
			ab = strings.TrimPrefix(l, "# branch.ab ")
		case l != "" && !strings.HasPrefix(l, "#"):
			changes++
		}
	}
	dirty := "clean"
	if changes > 0 {
		dirty = fmt.Sprintf("%d changes", changes)
	}
	if up == "" {
		up = "no upstream"
	}
	return strings.TrimSpace(head + " · " + up + " " + ab + " · " + dirty)
}

type Branch struct {
	Name, Label string
	Remote      bool
}

func branches(p Project) ([]Branch, error) {
	s, e := output(p.Path, "git", "for-each-ref", "--format=%(refname)%09%(upstream:short)%09%(upstream:track)%09%(symref)", "refs/heads", "refs/remotes")
	if e != nil {
		return nil, e
	}
	var bs []Branch
	for _, l := range strings.Split(s, "\n") {
		f := strings.Split(l, "\t")
		if len(f) < 3 || len(f) > 3 && f[3] != "" {
			continue
		}
		remote := strings.HasPrefix(f[0], "refs/remotes/")
		n := strings.TrimPrefix(strings.TrimPrefix(f[0], "refs/heads/"), "refs/remotes/")
		if n == "" {
			continue
		}
		label := n
		if remote {
			label += " [remote]"
		} else if f[1] != "" {
			label += " → " + f[1] + " " + f[2]
			if f[2] == "" {
				label += "[up to date]"
			}
		} else {
			label += " [no upstream]"
		}
		bs = append(bs, Branch{n, label, remote})
	}
	return bs, nil
}
func worktrees(p Project) ([]Project, error) {
	s, e := output(p.Path, "git", "worktree", "list", "--porcelain")
	if e != nil {
		return nil, e
	}
	var ps []Project
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, "worktree ") {
			v := strings.TrimPrefix(l, "worktree ")
			ps = append(ps, Project{v, filepath.Base(v), kind(v)})
		}
	}
	return ps, nil
}
func matches(s, q string) bool {
	s = strings.ToLower(s)
	for _, word := range strings.Fields(strings.ToLower(q)) {
		if strings.Contains(s, word) {
			continue
		}
		r := []rune(word)
		i := 0
		for _, c := range s {
			if i < len(r) && c == r[i] {
				i++
			}
		}
		if i != len(r) {
			return false
		}
	}
	return true
}
func rootPath(s string) (string, error) {
	if s == "~" || strings.HasPrefix(s, "~/") {
		h, e := os.UserHomeDir()
		if e != nil {
			return "", e
		}
		s = filepath.Join(h, strings.TrimPrefix(strings.TrimPrefix(s, "~"), "/"))
	}
	return filepath.Abs(s)
}
func destination(root, name string) (string, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") || strings.HasPrefix(name, ".") {
		return "", fmt.Errorf("use a single visible directory name")
	}
	p := filepath.Join(root, name)
	if _, e := os.Lstat(p); !os.IsNotExist(e) {
		return "", fmt.Errorf("destination already exists or is inaccessible")
	}
	return p, nil
}
