package rdpm

import (
	"bufio"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
)

// eventKey keeps the existing navigation vocabulary while letting Tcell
// decode terminal escape sequences and Unicode input.
func eventKey(event *tcell.EventKey) string {
	switch event.Key() {
	case tcell.KeyRune:
		if unicode.IsPrint(event.Rune()) {
			return string(event.Rune())
		}
	case tcell.KeyLeft:
		return "left"
	case tcell.KeyRight:
		return "right"
	case tcell.KeyUp:
		return "up"
	case tcell.KeyDown:
		return "down"
	case tcell.KeyEnter:
		return "\r"
	case tcell.KeyEscape:
		return "esc"
	case tcell.KeyTab:
		return "\t"
	case tcell.KeyBacktab:
		return "backtab"
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		return "\x7f"
	case tcell.KeyCtrlC:
		return "\x03"
	case tcell.KeyF2, tcell.KeyF3, tcell.KeyF4, tcell.KeyF5, tcell.KeyF6,
		tcell.KeyF7, tcell.KeyF8, tcell.KeyF9, tcell.KeyF10:
		return fmt.Sprintf("F%d", int(event.Key()-tcell.KeyF1)+1)
	}
	return ""
}

func printableKey(k string) bool {
	r, n := utf8.DecodeRuneInString(k)
	return n == len(k) && n > 0 && unicode.IsPrint(r)
}

func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r >= 128 && r < 160 {
			return ' '
		}
		return r
	}, s)
}
func erase(s string) string {
	_, n := utf8.DecodeLastRuneInString(s)
	if n == 0 {
		return s
	}
	return s[:len(s)-n]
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
func app(root, query string, failFastGit bool) error {
	screen, err := tcell.NewScreen()
	if err != nil {
		return fmt.Errorf("open terminal: %w", err)
	}
	if err := screen.Init(); err != nil {
		return fmt.Errorf("initialize terminal: %w", err)
	}
	titles, restoreTitle := openTerminalTitle()
	defer restoreTitle()
	defer screen.Fini()
	titles.set(selectorTitle)
	return runUI(screen, root, query, titles.set, failFastGit)
}

// Only the foreground loop reads terminal input or updates UI state.
// Interrupt events wake it to consume completed background status scans.
func runUI(screen tcell.Screen, root, query string, setTitle func(string), failFastGit bool) error {
	var e, terminalErr error
	foreground := func(fn func() error) error {
		if err := screen.Suspend(); err != nil {
			return fmt.Errorf("suspend terminal: %w", err)
		}
		err := fn()
		if resumeErr := screen.Resume(); resumeErr != nil {
			terminalErr = fmt.Errorf("resume terminal: %w", resumeErr)
			return terminalErr
		}
		screen.Sync()
		return err
	}
	// The child owns its streams while running. Pause only after it exits,
	// while the normal terminal is still visible, to preserve resume hints.
	foregroundSession := func(p Project, b Branch, o Options) error {
		err := foreground(func() error {
			branch := ""
			_, usage := agyUsageRuntime(o.Agent)
			titleProject := p
			if usage {
				titleProject = Project{Path: "AGY usage", Name: "AGY usage"}
			}
			setTitle(projectTitle(titleProject, branch, agentTitle(o.Agent)))
			err := execute(p, b, o, func() {
				branch = activeTitleBranch(p)
				setTitle(projectTitle(p, branch, agentTitle(o.Agent)))
			})
			state := "Finished"
			if err != nil {
				state = "Failed"
				fmt.Fprintln(os.Stderr, err)
			}
			setTitle(projectTitle(titleProject, branch, state))
			if usage {
				fmt.Fprint(os.Stdout, "\nPress Enter to return to RDPM: ")
			} else {
				fmt.Fprint(os.Stdout, "\nPress Enter to return to RDPM (copy any resume ID first): ")
			}
			_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
			return err
		})
		setTitle(selectorTitle)
		return err
	}
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				_ = screen.PostEvent(tcell.NewEventInterrupt(nil))
			}
		}
	}()
	defer func() { close(done); <-stopped }()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)
	o := defaultOptions()
	o.FailFastGit = failFastGit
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
	recent, err := loadRecent()
	if err != nil {
		message = "Recent launch history unavailable: " + err.Error()
	}
	remember := func(p Project, b Branch, o Options) {
		recent = rememberRecent(recent, p, b, o)
		if err := saveRecent(recent); err != nil {
			fmt.Fprintln(os.Stderr, "Warning: could not save recent configuration:", err)
		}
	}
	modal := ""
	input := ""
	mi := 0
	var bs []Branch
	var ws []Project
	var cloneURL string
	var picker agentPicker
	var p Project
	openPicker := func(launch bool) {
		picker = newAgentPicker(o, launch)
		if p.Kind == "git" {
			available, err := branches(p)
			if err != nil {
				picker.message = "Cannot list branches: " + err.Error()
			} else {
				picker.setBranches(branch, available)
			}
		}
		picker.setRecent(recent, p.Path)
		modal = "Agent"
	}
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
	redraw := true
	for {
		if terminalErr != nil {
			return terminalErr
		}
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
		list := filterProjects(ps, query)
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
		redraw = redraw || dirty
		if redraw {
			w, h := screen.Size()
			picker.optionColumns = agentOptionColumns(w, h)
			renderUI(screen, uiView{
				root: root, query: query, list: list, selected: p, statuses: statuses,
				index: idx, focus: focus, option: opt, options: o, branch: branch,
				image: image, container: containerLabel(containers, p), message: message,
				modal: modal, input: input, modalIndex: mi, branches: bs, worktrees: ws,
				picker: picker,
			})
			redraw = false
		}
		event := screen.PollEvent()
		if event == nil {
			return nil
		}
		var k string
		switch event := event.(type) {
		case *tcell.EventResize:
			screen.Sync()
			redraw = true
			continue
		case *tcell.EventKey:
			k = eventKey(event)
		default:
			continue
		}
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
				continue
			}
			switch modal {
			case "Agent":
				if k == "\r" || k == "\n" || k == "F10" {
					updated, ok := picker.accept()
					if !ok {
						continue
					}
					oldEngine := o.Engine
					o = updated
					if _, usage := agyUsageRuntime(o.Agent); !usage {
						if selected, ok := picker.selectedBranch(); ok {
							branch = selected
						}
					}
					if oldEngine != o.Engine {
						refreshEngine()
					}
					modal = ""
					if picker.launch {
						if _, usage := agyUsageRuntime(o.Agent); !usage && p.Path == "" {
							message = "Select a project or choose AGY usage"
							o.Agent, o.SessionID = "Ask me", ""
							continue
						}
						remember(p, branch, o)
						e = foregroundSession(p, branch, o)
						if e != nil {
							message = e.Error()
						} else {
							message = "Session finished"
						}
						_, usage := agyUsageRuntime(o.Agent)
						o.Agent, o.SessionID = "Ask me", ""
						if !usage {
							refresh()
						}
					}
				} else {
					picker.key(k)
				}
			case "Branch", "Worktree":
				n := 0
				var filtered []Branch
				if modal == "Branch" {
					for _, b := range bs {
						if matches(b.Label, input) {
							filtered = append(filtered, b)
						}
					}
					n = len(filtered)
				} else {
					n = len(ws)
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
					}
					modal = ""
				} else if modal == "Branch" {
					if k == "\x7f" || k == "\b" {
						input = erase(input)
						mi = 0
					} else if printableKey(k) {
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
							err = foreground(func() error { return run(root, Step{"git", []string{"clone", "--", cloneURL, v}}) })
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
				} else if printableKey(k) {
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
					idx = max(0, len(list)-1)
				}
				chosen = Project{}
				branch = Branch{}
			} else {
				opt = (opt + d + optionCount) % optionCount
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
				err := foreground(func() error { return run(p.Path, Step{"git", []string{"fetch", "--all"}}) })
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
			openPicker(false)
		case " ":
			if focus == 0 {
				query += k
				idx = 0
				chosen = Project{}
				branch = Branch{}
				break
			}
			oldEngine := o.Engine
			toggleOption(&o, opt)
			if oldEngine != o.Engine {
				refreshEngine()
			}
		case "F10", "\r", "\n":
			if _, usage := agyUsageRuntime(o.Agent); !usage && p.Path == "" && o.Agent != "Ask me" {
				message = "Select a project or choose AGY usage (F8)"
				continue
			}
			if o.Agent == "Ask me" {
				openPicker(true)
			} else {
				remember(p, branch, o)
				e = foregroundSession(p, branch, o)
				if e != nil {
					message = e.Error()
				} else {
					message = "Session finished"
				}
				if _, usage := agyUsageRuntime(o.Agent); !usage {
					refresh()
				}
			}
		case "\x7f", "\b":
			if focus == 0 {
				query = erase(query)
				idx = 0
				chosen = Project{}
				branch = Branch{}
			}
		default:
			if focus == 0 && printableKey(k) {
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
