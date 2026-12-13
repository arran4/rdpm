package rdpm

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Project struct{ Path, Name, Kind string }

func kind(dir string) string {
	return kindFS(os.DirFS(dir), ".")
}

func kindFS(fsys fs.FS, dir string) string {
	if info, err := fs.Stat(fsys, path.Join(dir, ".git")); err == nil {
		if info.IsDir() {
			return "git"
		}
		return "worktree"
	}
	if _, err := fs.Stat(fsys, path.Join(dir, "go.work")); err == nil {
		return "workspace"
	}
	return "directory"
}

func discover(root string) ([]Project, error) {
	return discoverFS(os.DirFS(root), root)
}

func discoverFS(fsys fs.FS, root string) ([]Project, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read project directory %q: %w", root, err)
	}
	var projects []Project
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		info, err := fs.Stat(fsys, name)
		if err == nil && info.IsDir() {
			projects = append(projects, Project{filepath.Join(root, name), name, kindFS(fsys, name)})
		}
	}
	return projects, nil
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
