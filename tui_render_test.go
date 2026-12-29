package rdpm

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func simulated(t *testing.T, w, h int) tcell.SimulationScreen {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Fini)
	s.SetSize(w, h)
	return s
}

func screenText(s tcell.SimulationScreen) string {
	cells, w, h := s.GetContents()
	var b strings.Builder
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			cell := cells[y*w+x]
			if len(cell.Runes) > 0 {
				b.WriteString(string(cell.Runes))
			} else {
				b.WriteByte(' ')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func exampleView() uiView {
	p := Project{"/src/go-subcommand", "go-subcommand", "git"}
	return uiView{root: "/src", query: "go", list: []Project{p, {"/src/gogenmux", "gogenmux", "git"}}, selected: p,
		statuses: map[string]string{p.Path: "main · origin/main +0 -2 · clean"}, options: defaultOptions(), image: "image cached", container: "not listed"}
}

func TestResponsiveRendering(t *testing.T) {
	for _, tt := range []struct {
		name string
		w, h int
		want []string
	}{
		{"wide", 120, 32, []string{"PROJECTS (2)", "SELECTED PROJECT", "LAUNCH OPTIONS", "EXECUTION PREVIEW", "git fetch --all", "run-dev-podman.sh", "Ask me", "[x] YOLO mode", "F2 Branch"}},
		{"compact", 80, 24, []string{"PROJECTS (2)", "LAUNCH OPTIONS", "Ask me", "[x] YOLO mode", "F2 Branch", "F8 Agent", "run-dev-podman.sh"}},
		{"narrow", 40, 15, []string{"PROJECTS (2)", "go-subcommand", "F2 Br", "F10 Run", "Esc Ctrl-C"}},
		{"tiny", 20, 8, []string{"RDPM"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := simulated(t, tt.w, tt.h)
			renderUI(s, exampleView())
			got := screenText(s)
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q:\n%s", want, got)
				}
			}
		})
	}
}

func TestModalAndFocusRendering(t *testing.T) {
	s := simulated(t, 110, 30)
	v := exampleView()
	v.modal = "Branch"
	v.input = "release"
	v.branches = []Branch{{Label: "main"}, {Label: "release/v2"}, {Label: "release/v3"}}
	v.modalIndex = 1
	renderUI(s, v)
	got := screenText(s)
	for _, want := range []string{"release/v2", "› release/v3", "Search: release", "Esc Cancel"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
	v.modal = ""
	v.focus = 1
	v.option = optionPersist
	s.SetSize(40, 15)
	renderUI(s, v)
	if got := screenText(s); !strings.Contains(got, "[ ] Persistent container") || !strings.Contains(got, "F8: Ask me") {
		t.Fatalf("focused option hidden:\n%s", got)
	}
}

func TestTerminalCellWidthAndInput(t *testing.T) {
	s := simulated(t, 40, 15)
	c := canvas{s, 40, 15, styles(s)}
	c.text(0, 0, 4, "界e\u0301x", tcell.StyleDefault)
	s.Show()
	got := screenText(s)
	if !strings.Contains(got, "界") || !strings.Contains(got, "e\u0301") {
		t.Fatalf("Unicode lost: %q", got)
	}
	k := eventKey(tcell.NewEventKey(tcell.KeyRune, 'é', tcell.ModNone))
	if k != "é" || !printableKey(k) || printableKey("up") || erase("aé") != "a" {
		t.Fatalf("unexpected Unicode key handling: %q", k)
	}
	if eventKey(tcell.NewEventKey(tcell.KeyF10, 0, tcell.ModNone)) != "F10" {
		t.Fatal("F10 mapping")
	}
}

func TestPreviewUsesLaunchPlan(t *testing.T) {
	v := exampleView()
	v.options.Agent = "Codex resume"
	v.options.GPU = true
	v.branch = Branch{Name: "feature", Label: "feature"}
	got := strings.Join(preview(v), "\n")
	for _, want := range []string{"git fetch --all", "git switch --no-guess -- feature", "pull --ff-only --no-rebase --no-autostash (if upstream exists)", "run-dev-podman.sh --gpu -- codex --dangerously-bypass-approvals-and-sandbox resume"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	v.selected.Kind = "directory"
	if got := strings.Join(preview(v), "\n"); strings.Contains(got, "git ") {
		t.Fatalf("non-git preview: %s", got)
	}
	v.selected.Kind = "worktree"
	if got := strings.Join(preview(v), "\n"); !strings.Contains(got, "not supported") {
		t.Fatalf("worktree preview: %s", got)
	}
}

func TestYOLOVisibleWhenFocused(t *testing.T) {
	for _, size := range [][2]int{{120, 32}, {94, 25}, {80, 24}, {40, 15}, {48, 12}} {
		s := simulated(t, size[0], size[1])
		v := exampleView()
		v.focus, v.option = 1, optionYOLO
		renderUI(s, v)
		if got := screenText(s); !strings.Contains(got, "[x] YOLO mode") {
			t.Fatalf("YOLO hidden at %v:\n%s", size, got)
		}
		v.options.YOLO = false
		renderUI(s, v)
		if got := screenText(s); !strings.Contains(got, "[ ] YOLO mode") {
			t.Fatalf("YOLO off hidden at %v:\n%s", size, got)
		}
	}
}

func TestOpenCodeYOLOWarning(t *testing.T) {
	v := exampleView()
	v.options.Agent = "OpenCode server"
	v.modal = "Agent"
	v.picker = newAgentPicker(v.options, false)
	s := simulated(t, 100, 30)
	renderUI(s, v)
	if got := screenText(s); !strings.Contains(got, "YOLO unavailable for OpenCode") {
		t.Fatal(got)
	}
	if got := strings.Join(preview(v), "\n"); !strings.Contains(got, "YOLO not applied") {
		t.Fatal(got)
	}
	v.options.YOLO = false
	v.picker = newAgentPicker(v.options, false)
	renderUI(s, v)
	if got := screenText(s); strings.Contains(got, "YOLO unavailable") {
		t.Fatal(got)
	}
	if got := strings.Join(preview(v), "\n"); strings.Contains(got, "YOLO not applied") {
		t.Fatal(got)
	}
}

func TestFailFastGitVisibleWhenFocused(t *testing.T) {
	for _, size := range [][2]int{{120, 32}, {80, 24}, {40, 15}, {48, 12}} {
		s := simulated(t, size[0], size[1])
		v := exampleView()
		v.focus, v.option = 1, optionCount-1
		for _, strict := range []bool{false, true} {
			v.options.FailFastGit = strict
			renderUI(s, v)
			want := "[ ] Fail fast on Git errors"
			if strict {
				want = "[x] Fail fast on Git errors"
			}
			if got := screenText(s); !strings.Contains(got, want) {
				t.Fatalf("Git policy hidden at %v: %s", size, got)
			}
		}
	}
}
