package rdpm

import (
	"reflect"
	"strings"
	"testing"
)

const testConversation = "00000000-0000-4000-8000-000000000001"

func TestAgentPickerModes(t *testing.T) {
	for _, row := range agentRows {
		for _, mode := range row.modes {
			o := defaultOptions()
			o.Agent = mode.agent
			p := newAgentPicker(o, false)
			if p.mode() != mode {
				t.Fatalf("did not restore %s", mode.agent)
			}
			if mode.id {
				p.input = testConversation
			}
			out, ok := p.accept()
			if !ok || out.Agent != mode.agent {
				t.Fatalf("%s: accepted=%v, options=%+v", mode.agent, ok, out)
			}
			if mode.agent == "Ask me" {
				continue
			}
			if _, err := command(out); err != nil {
				t.Fatalf("%s: %v", mode.agent, err)
			}
		}
	}
}

func TestAgentPickerNavigation(t *testing.T) {
	o := defaultOptions()
	p := newAgentPicker(o, true)
	if p.mode().agent != "Shell" {
		t.Fatal(p.mode())
	}
	if p.focus != agentFocusOptions {
		t.Fatal("launch should focus options first")
	}
	p.key("\t")
	p.key("up")
	if p.mode().agent != "Shell" {
		t.Fatal("Ask me cannot launch")
	}
	for _, key := range []string{"down", "down", "right", "right", "right", "right"} {
		p.key(key)
	}
	if p.mode().agent != "Codex resume by ID" {
		t.Fatal(p.mode())
	}
	if _, ok := p.accept(); ok || p.focus != agentFocusID {
		t.Fatal("empty ID should stay in editor")
	}
	for _, r := range testConversation {
		p.key(string(r))
	}
	p.key("\t")
	if p.focus != agentFocusOptions {
		t.Fatal("tab did not reach options")
	}
	// Turn Fetch off, switch engine, disable YOLO, and keep the
	// original Options untouched until acceptance.
	p.key(" ")
	p.key("down")
	p.key("down")
	p.key(" ")
	p.option = optionYOLO
	p.key(" ")
	p.key("backtab")
	p.key("backtab")
	if p.focus != agentFocusGrid {
		t.Fatal("reverse tab did not reach grid")
	}
	out, ok := p.accept()
	if !ok || out.SessionID != testConversation || out.Fetch || out.YOLO || out.Engine != "docker" || !o.Fetch || !o.YOLO || o.Engine != "podman" {
		t.Fatalf("bad draft/commit: %v %+v %+v", ok, out, o)
	}
	got, err := command(out)
	want := Step{"run-dev-docker.sh", []string{"--", "codex", "resume", testConversation}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v %v, want %+v", got, err, want)
	}
	p.key("down")
	if p.mode().agent != "OpenCode server" || p.col != 0 || p.input != "" {
		t.Fatal("moving to a one-mode program did not clamp or clear ID")
	}
}

func TestAGYUsageHostFirst(t *testing.T) {
	want := []string{"AGY usage host", "AGY usage podman", "AGY usage docker"}
	p := newAgentPicker(defaultOptions(), true)
	p.key("\t")
	for range 4 {
		p.key("down")
	}
	for i, agent := range want {
		if p.mode().agent != agent {
			t.Fatalf("position %d: got %s, want %s", i, p.mode().agent, agent)
		}
		o, ok := p.accept()
		if !ok || o.Agent != agent {
			t.Fatalf("wrong accepted mode: %+v", o)
		}
		restored := newAgentPicker(o, true)
		if restored.mode().agent != agent {
			t.Fatalf("configured mode restored incorrectly: %s", restored.mode().agent)
		}
		restored.setRecent([]recentLaunch{{Options: o}}, "")
		if got, ok := restored.accept(); !ok || got.Agent != agent {
			t.Fatalf("recent mode restored incorrectly: %+v", got)
		}
		p.key("right")
	}
	for i := len(want) - 1; i >= 0; i-- {
		if p.mode().agent != want[i] {
			t.Fatalf("reverse position %d: got %s, want %s", i, p.mode().agent, want[i])
		}
		p.key("left")
	}
	// Verify real wide screen places the visible labels in that order.
	v := exampleView()
	v.modal = "Agent"
	v.picker = p
	screen := simulated(t, 120, 32)
	renderUI(screen, v)
	got := screenText(screen)
	start := strings.Index(got, "AGY usage")
	if start < 0 {
		t.Fatalf("usage row missing:\n%s", got)
	}
	row := strings.SplitN(got[start:], "\n", 2)[0]
	host, podman, docker := strings.Index(row, "Host"), strings.Index(row, "Podman"), strings.Index(row, "Docker")
	if host < 0 || podman <= host || docker <= podman {
		t.Fatalf("usage row order not visible:\n%s", got)
	}
}

func TestAntigravityConversationID(t *testing.T) {
	for _, yolo := range []bool{true, false} {
		o := defaultOptions()
		o.Agent, o.SessionID, o.YOLO = "Antigravity continue by ID", testConversation, yolo
		want := []string{"--", "agy"}
		if yolo {
			want = append(want, "--dangerously-skip-permissions")
		}
		want = append(want, "--conversation="+testConversation)
		got, err := command(o)
		if err != nil || !reflect.DeepEqual(got.Args, want) {
			t.Fatalf("got %+v %v, want %v", got, err, want)
		}
		o.SessionID = "--continue"
		if _, err := command(o); err == nil {
			t.Fatal("accepted an option as conversation ID")
		}
	}
}

func TestAgentGridRendering(t *testing.T) {
	for _, size := range [][2]int{{120, 32}, {80, 24}, {40, 15}, {32, 12}} {
		s := simulated(t, size[0], size[1])
		v := exampleView()
		v.modal = "Agent"
		v.options.Agent = "Codex resume by ID"
		v.picker = newAgentPicker(v.options, true)
		v.picker.key("\t")
		renderUI(s, v)
		got := screenText(s)
		for _, want := range []string{"Codex", "By ID", "Tab fields"} {
			if !strings.Contains(got, want) {
				t.Errorf("%v missing %q:\n%s", size, want, got)
			}
		}
		v.picker.key("\t")
		v.picker.input = testConversation
		renderUI(s, v)
		got = screenText(s)
		if !strings.Contains(got, "session ID") || !strings.Contains(got, "000000001") {
			t.Errorf("%v ID field hidden:\n%s", size, got)
		}
		v.picker.key("\t")
		v.picker.option = optionYOLO
		renderUI(s, v)
		got = screenText(s)
		if !strings.Contains(got, "[x] YOLO mode") {
			t.Errorf("%v toggle hidden:\n%s", size, got)
		}
		if size[0] == 120 {
			t.Logf("Wide grid:\n%s", got)
		}
	}
}

func TestShellModes(t *testing.T) {
	for _, engine := range []string{"podman", "docker"} {
		for i, tt := range []struct {
			label string
			args  []string
		}{
			{"Default", nil},
			{"sh", []string{"--", "sh"}},
			{"bash", []string{"--", "bash"}},
			{"zsh", []string{"--", "zsh"}},
		} {
			o := defaultOptions()
			o.Engine = engine
			p := newAgentPicker(o, true)
			p.key("\t")
			for j := 0; j < i; j++ {
				p.key("right")
			}
			if p.mode().label != tt.label {
				t.Fatalf("mode %d: %+v", i, p.mode())
			}
			out, ok := p.accept()
			if !ok {
				t.Fatal("shell choice rejected")
			}
			got, err := command(out)
			want := Step{"run-dev-" + engine + ".sh", tt.args}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("%s/%s: got %+v %v, want %+v", engine, tt.label, got, err, want)
			}
			out.Persist, out.GPU = true, true
			got, err = command(out)
			want.Args = append([]string{"--persist-container", "--gpu"}, tt.args...)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("%s/%s with extras: got %+v %v, want %+v", engine, tt.label, got, err, want)
			}
		}
	}
}

func TestLaunchOptionsParity(t *testing.T) {
	o := defaultOptions()
	p := newAgentPicker(o, false)
	if p.focus != agentFocusOptions {
		t.Fatal("skip unavailable ID editor")
	}
	want := o
	want.Fetch, want.Pull, want.Persist, want.GPU, want.YOLO, want.FailFastGit = false, false, true, true, false, true
	want.Engine = "docker"
	for i := range optionCount {
		if p.option != i {
			t.Fatalf("option %d unreachable", i)
		}
		p.key(" ")
		p.key("down")
	}
	got, ok := p.accept()
	if !ok || got != want {
		t.Fatalf("all seven extras should be selectable: got %+v, want %+v", got, want)
	}
	if p.option != 0 || o != defaultOptions() {
		t.Fatal("option traversal did not wrap or original state changed")
	}
	main := o
	for i := range optionCount {
		toggleOption(&main, i)
	}
	if main != got {
		t.Fatalf("main and grid diverged: %+v vs %+v", main, got)
	}
	// The same seven controls, once each, with no second program picker.
	s := simulated(t, 76, 20)
	c := canvas{s, 76, 20, styles(s)}
	c.agentOptions(rect{0, 0, 76, 20}, p, 2)
	s.Show()
	text := screenText(s)
	for _, label := range optionLabels(want) {
		if strings.Count(text, label) != 1 {
			t.Fatalf("missing/duplicate extra %q:\n%s", label, text)
		}
	}
	if strings.Contains(text, "Agent:") || strings.Contains(text, "Ask me") {
		t.Fatalf("redundant program picker rendered:\n%s", text)
	}
}

func TestAgentPickerBranchDraftAndLayout(t *testing.T) {
	o := defaultOptions()
	current := Branch{Name: "main", Label: "main"}
	remote := Branch{Name: "origin/topic", Label: "origin/topic [remote]", Remote: true}
	p := newAgentPicker(o, true)
	p.setBranches(current, []Branch{current, remote})
	if p.focus != agentFocusOptions {
		t.Fatal("expected options focused above branch and mode")
	}
	p.key("\t")
	if p.focus != agentFocusBranch {
		t.Fatal("branch must precede mode")
	}
	for _, k := range "topic" {
		p.key(string(k))
	}
	got, ok := p.selectedBranch()
	if !ok || got != remote || current.Name != "main" {
		t.Fatalf("wrong draft branch: %+v", got)
	}
	p.key("x")
	if _, ok := p.accept(); ok || p.focus != agentFocusBranch {
		t.Fatal("no match must prevent launch")
	}
	p.key("\x7f")
	p.key("\t")
	p.key("down")
	p.key("right")
	out, ok := p.accept()
	if !ok || out.Agent != "Antigravity continue" {
		t.Fatalf("unexpected accepted mode: %+v", out)
	}
	steps := gitSteps(Project{Kind: "git"}, remote, out)
	if len(steps) != 2 || !reflect.DeepEqual(steps[1].Args, []string{"switch", "--no-guess", "--track", "--", remote.Name}) {
		t.Fatalf("unsafe branch launch: %+v", steps)
	}
	for _, size := range [][2]int{{120, 32}, {40, 15}, {32, 12}} {
		screen := simulated(t, size[0], size[1])
		v := exampleView()
		v.modal, v.picker = "Agent", p
		v.picker.focus = agentFocusBranch
		renderUI(screen, v)
		got := screenText(screen)
		if !strings.Contains(got, "Branch") || !strings.Contains(got, "origin/topic") {
			t.Fatalf("branch inaccessible at %v:\n%s", size, got)
		}
		if size[0] == 120 && !(strings.Index(got, "Options") < strings.Index(got, "Branch") && strings.Index(got, "Branch") < strings.Index(got, "Antigravity")) {
			t.Fatalf("sections not in focus order:\n%s", got)
		}
	}
}
