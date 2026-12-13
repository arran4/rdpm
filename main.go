package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

func tty(args ...string) (string, error) {
	c := exec.Command("stty", args...)
	c.Stdin = os.Stdin
	b, e := c.Output()
	return strings.TrimSpace(string(b)), e
}
func key() string {
	var b [1]byte
	n, e := os.Stdin.Read(b[:])
	if n == 0 || e != nil {
		return ""
	}
	if b[0] != 27 {
		return string(b[:])
	}
	s := ""
	for i := 0; i < 8; i++ {
		n, _ = os.Stdin.Read(b[:])
		if n == 0 {
			break
		}
		s += string(b[:])
		if strings.ContainsRune("ABCD~PQRSZ", rune(b[0])) {
			break
		}
	}
	switch s {
	case "[A", "OA":
		return "up"
	case "[B", "OB":
		return "down"
	case "[Z":
		return "backtab"
	case "OQ", "[12~":
		return "F2"
	case "OR", "[13~":
		return "F3"
	case "OS", "[14~":
		return "F4"
	case "[15~":
		return "F5"
	case "[17~":
		return "F6"
	case "[18~":
		return "F7"
	case "[19~":
		return "F8"
	case "[20~":
		return "F9"
	case "[21~":
		return "F10"
	}
	return "esc"
}
func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r >= 128 && r < 160 {
			return ' '
		}
		return r
	}, s)
}
func cut(s string, n int) string {
	r := []rune(safe(s))
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return string(r)
}
func erase(s string) string {
	_, n := utf8.DecodeLastRuneInString(s)
	if n == 0 {
		return s
	}
	return s[:len(s)-n]
}
func size() (int, int) {
	s, _ := tty("size")
	f := strings.Fields(s)
	if len(f) == 2 {
		h, _ := strconv.Atoi(f[0])
		w, _ := strconv.Atoi(f[1])
		if h > 12 && w > 20 {
			return h, w
		}
	}
	return 24, 100
}

type result struct{ path, status string }
type engineResult struct {
	containers map[string]bool
	image      string
}

func scan(ps []Project) chan result {
	ch := make(chan result, len(ps))
	jobs := make(chan Project, len(ps))
	for _, p := range ps {
		jobs <- p
	}
	close(jobs)
	for i := 0; i < 4; i++ {
		go func() {
			for p := range jobs {
				ch <- result{p.Path, gitStatus(p)}
			}
		}()
	}
	return ch
}
func app(root, query string) error {
	old, e := tty("-g")
	if e != nil {
		return fmt.Errorf("rdpm needs an interactive terminal: %w", e)
	}
	raw := func() {
		_, _ = tty("-icanon", "-echo", "-isig", "-ixon", "min", "0", "time", "1")
		fmt.Print("\033[?1049h\033[?25l")
	}
	restore := func() { fmt.Print("\033[?25h\033[?1049l"); _, _ = tty(old) }
	raw()
	defer restore()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)
	o := Options{Fetch: true, Pull: true, Engine: "podman", Agent: "Ask me"}
	var ps []Project
	var statuses map[string]string
	var jobs chan result
	var containers map[string]bool
	var image string
	var engineJobs chan engineResult
	refreshEngine := func() {
		containers = nil
		image = "checking image…"
		ch := make(chan engineResult, 1)
		engineJobs = ch
		engine := o.Engine
		go func() { m, i := inventory(engine); ch <- engineResult{m, i} }()
	}
	idx, focus, opt := 0, 0, 0
	var branch Branch
	var chosen Project
	message := ""
	modal := ""
	input := ""
	mi := 0
	var bs []Branch
	var ws []Project
	var cloneURL string
	askLaunch := false
	refresh := func() {
		var err error
		ps, err = discover(root)
		if err != nil {
			message = err.Error()
		}
		statuses = map[string]string{}
		jobs = scan(ps)
		refreshEngine()
		idx = 0
		chosen = Project{}
		branch = Branch{}
	}
	refresh()
	var p Project
	h, w := size()
	lastSize := time.Now()
	redraw := true
	for {
		dirty := false
		select {
		case <-signals:
			return nil
		default:
		}
		select {
		case r := <-engineJobs:
			containers, image = r.containers, r.image
			dirty = true
			engineJobs = nil
		default:
		}
		for {
			select {
			case r := <-jobs:
				statuses[r.path] = r.status
				dirty = true
			default:
				goto drained
			}
		}
	drained:
		var list []Project
		for _, v := range ps {
			if matches(v.Name+" "+v.Path, query) {
				list = append(list, v)
			}
		}
		if idx >= len(list) {
			idx = len(list) - 1
		}
		if idx < 0 {
			idx = 0
		}
		p = Project{}
		if len(list) > 0 {
			p = list[idx]
		}
		if chosen.Path != "" {
			p = chosen
		}
		if time.Since(lastSize) > time.Second {
			nh, nw := size()
			if nh != h || nw != w {
				redraw = true
			}
			h, w = nh, nw
			lastSize = time.Now()
		}
		redraw = redraw || dirty
		opts := []string{fmt.Sprintf("Fetch all: %t", o.Fetch), fmt.Sprintf("Pull ff-only: %t", o.Pull), "Engine: " + o.Engine, "Agent: " + o.Agent, fmt.Sprintf("Persistent container: %t", o.Persist), fmt.Sprintf("GPU: %t", o.GPU)}
		var lines []string
		lines = append(lines, "RDPM  "+root, "Search: "+query, "PROJECT  /  BRANCH · UPSTREAM · STATUS")
		limit := h - 13
		if limit < 1 {
			limit = 1
		}
		start := idx - limit + 1
		if start < 0 {
			start = 0
		}
		for i := start; i < len(list) && i < start+limit; i++ {
			v := list[i]
			mark := "  "
			if i == idx {
				mark = "> "
			}
			s := statuses[v.Path]
			if s == "" {
				s = "checking…"
			}
			lines = append(lines, mark+v.Name+"  "+s)
		}
		if len(list) == 0 {
			lines = append(lines, "  No matching projects")
		}
		lines = append(lines, "Selected: "+p.Path+"  "+branch.Label, "Engine: "+image+" · container "+containerLabel(containers, p), "Options (Tab, arrows, Space):")
		for i := range opts {
			if focus == 1 && i == opt {
				opts[i] = "[" + opts[i] + "]"
			}
		}
		lines = append(lines, strings.Join(opts[:3], "  "), strings.Join(opts[3:], "  "))
		lines = append(lines, "F2 Branch  F3 Worktree  F4 Root  F5 Refresh", "F6 Empty  F7 Clone  F8 Agent  F9 Fetch  F10 Launch", "Enter Select/Launch · Esc Back/Quit · Ctrl-C Quit", message)
		if modal != "" {
			lines = []string{"RDPM — " + modal, "Esc Cancel · Enter Select"}
			switch modal {
			case "Branch":
				lines = append(lines, "Search: "+input)
				n := 0
				first := mi - (h - 5) + 1
				if first < 0 {
					first = 0
				}
				for _, b := range bs {
					if matches(b.Label, input) {
						if n >= first && n < first+h-5 {
							mark := "  "
							if n == mi {
								mark = "> "
							}
							lines = append(lines, mark+b.Label)
						}
						n++
					}
				}
			case "Worktree":
				first := mi - (h - 4) + 1
				if first < 0 {
					first = 0
				}
				for i, v := range ws {
					if i < first || i >= first+h-4 {
						continue
					}
					mark := "  "
					if i == mi {
						mark = "> "
					}
					lines = append(lines, mark+v.Path)
				}
			case "Agent":
				for i, a := range agents {
					mark := "  "
					if i == mi {
						mark = "> "
					}
					lines = append(lines, mark+a)
				}
			default:
				lines = append(lines, input)
			}
			lines = append(lines, message)
		}
		if redraw {
			fmt.Print("\033[H\033[2J")
			for i, l := range lines {
				if i >= h-1 {
					break
				}
				fmt.Println(cut(l, w-1))
			}
			redraw = false
		}
		k := key()
		if k == "" {
			continue
		}
		redraw = true
		if k == "\x03" {
			return nil
		}
		if modal != "" {
			if k == "esc" {
				modal = ""
				askLaunch = false
				continue
			}
			switch modal {
			case "Branch", "Worktree", "Agent":
				n := 0
				var filtered []Branch
				if modal == "Branch" {
					for _, b := range bs {
						if matches(b.Label, input) {
							filtered = append(filtered, b)
						}
					}
					n = len(filtered)
				} else if modal == "Worktree" {
					n = len(ws)
				} else {
					n = len(agents)
				}
				if k == "up" && mi > 0 {
					mi--
				}
				if k == "down" && mi+1 < n {
					mi++
				}
				if k == "\n" || k == "\r" {
					if n == 0 || mi >= n {
						continue
					}
					switch modal {
					case "Branch":
						branch = filtered[mi]
					case "Worktree":
						chosen = ws[mi]
						branch = Branch{}
					case "Agent":
						o.Agent = agents[mi]
					}
					modal = ""
					if askLaunch {
						askLaunch = false
						if o.Agent != "Ask me" {
							restore()
							e = execute(p, branch, o)
							raw()
							if e != nil {
								message = e.Error()
							} else {
								message = "Session finished"
							}
							o.Agent = "Ask me"
							refresh()
						}
					}
				} else if modal == "Branch" {
					if k == "\x7f" || k == "\b" {
						input = erase(input)
						mi = 0
					} else if len(k) == 1 && k[0] >= 32 {
						input += k
						mi = 0
					}
				}
			default:
				if k == "\n" || k == "\r" {
					switch modal {
					case "Root":
						v, err := rootPath(input)
						if err == nil {
							_, err = discover(v)
						}
						if err != nil {
							message = err.Error()
							continue
						}
						root = v
						query = ""
						refresh()
					case "Clone URL":
						if strings.TrimSpace(input) == "" {
							continue
						}
						cloneURL = input
						modal = "Clone destination"
						input = ""
						continue
					case "Empty project", "Clone destination":
						v, err := destination(root, input)
						if err != nil {
							message = err.Error()
							continue
						}
						if modal == "Empty project" {
							err = os.Mkdir(v, 0755)
						} else {
							restore()
							err = run(root, Step{"git", []string{"clone", "--", cloneURL, v}})
							raw()
						}
						if err != nil {
							message = err.Error()
							continue
						}
						query = input
						refresh()
					}
					modal = ""
				} else if k == "\x7f" || k == "\b" {
					input = erase(input)
				} else if len(k) == 1 && k[0] >= 32 {
					input += k
				}
			}
			continue
		}
		switch k {
		case "esc":
			if query != "" {
				query = ""
				idx = 0
				chosen = Project{}
				branch = Branch{}
			} else {
				return nil
			}
		case "\t", "backtab":
			focus = 1 - focus
		case "up", "down":
			d := 1
			if k == "up" {
				d = -1
			}
			if focus == 0 {
				idx += d
				if idx < 0 {
					idx = 0
				}
				if idx >= len(list) {
					idx = len(list) - 1
				}
				chosen = Project{}
				branch = Branch{}
			} else {
				opt = (opt + d + len(opts)) % len(opts)
			}
		case "F2":
			if p.Kind == "git" || p.Kind == "worktree" {
				bs, e = branches(p)
				if e != nil {
					message = e.Error()
				} else {
					bs = append([]Branch{{Label: "Keep current branch"}}, bs...)
					modal = "Branch"
					input = ""
					mi = 0
				}
			}
		case "F3":
			if p.Kind == "git" || p.Kind == "worktree" {
				ws, e = worktrees(p)
				if e != nil {
					message = e.Error()
				} else {
					modal = "Worktree"
					mi = 0
				}
			}
		case "F4":
			modal = "Root"
			input = root
		case "F5":
			refresh()
		case "F9":
			if p.Kind == "git" || p.Kind == "worktree" {
				restore()
				err := run(p.Path, Step{"git", []string{"fetch", "--all"}})
				raw()
				if err != nil {
					message = err.Error()
				} else {
					message = "Fetch completed"
				}
				statuses[p.Path] = gitStatus(p)
			}
		case "F6":
			modal = "Empty project"
			input = ""
		case "F7":
			modal = "Clone URL"
			input = ""
		case "F8":
			modal = "Agent"
			mi = 0
			for i, a := range agents {
				if a == o.Agent {
					mi = i
					break
				}
			}
		case " ":
			if focus == 0 {
				query += k
				idx = 0
				chosen = Project{}
				branch = Branch{}
				break
			}
			switch opt {
			case 0:
				o.Fetch = !o.Fetch
			case 1:
				o.Pull = !o.Pull
			case 2:
				if o.Engine == "podman" {
					o.Engine = "docker"
				} else {
					o.Engine = "podman"
				}
				refreshEngine()
			case 3:
				modal = "Agent"
				mi = 0
			case 4:
				o.Persist = !o.Persist
			case 5:
				o.GPU = !o.GPU
			}
		case "F10", "\r", "\n":
			if p.Path == "" {
				continue
			}
			if o.Agent == "Ask me" {
				modal = "Agent"
				mi = 1
				askLaunch = true
			} else {
				restore()
				e = execute(p, branch, o)
				raw()
				if e != nil {
					message = e.Error()
				} else {
					message = "Session finished"
				}
				refresh()
			}
		case "\x7f", "\b":
			if focus == 0 {
				query = erase(query)
				idx = 0
				chosen = Project{}
				branch = Branch{}
			}
		default:
			if focus == 0 && len(k) == 1 && k[0] >= 32 {
				query += k
				idx = 0
				chosen = Project{}
				branch = Branch{}
			}
		}
	}
}
func containerLabel(m map[string]bool, p Project) string {
	if p.Path == "" || m == nil {
		return "unknown"
	}
	rawName := os.Getenv("SANDBOX_NAME")
	if rawName == "" {
		rawName = filepath.Base(p.Path)
	}
	name := strings.ToLower(rawName)
	var b strings.Builder
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if !strings.HasSuffix(b.String(), "-") {
			b.WriteByte('-')
		}
	}
	n := strings.Trim(b.String(), "-")
	if n == "" {
		n = "default-project"
	}
	if m["dev-agent-"+n] {
		return "exists"
	}
	return "not listed"
}
func main() {
	home, _ := os.UserHomeDir()
	root := flag.String("root", filepath.Join(home, "Documents", "Projects"), "project directory")
	flag.Parse()
	r, e := rootPath(*root)
	if e == nil {
		e = app(r, strings.Join(flag.Args(), " "))
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
