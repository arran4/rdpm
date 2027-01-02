package rdpm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecentLaunchesPersistenceAndPickerDraft(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	o := defaultOptions()
	o.Agent = "Codex resume by ID"
	o.SessionID = testConversation
	b := Branch{Name: "topic", Label: "topic"}
	p := Project{Path: "/project"}
	recent := rememberRecent(nil, p, b, o)
	earlier := o
	earlier.Agent, earlier.Engine = "Antigravity continue", "docker"
	recent = rememberRecent(recent, p, Branch{}, earlier)
	recent = rememberRecent(recent, p, b, o)
	if len(recent) != 2 || recent[0].Options.Agent != o.Agent || recent[0].Options.SessionID != "" {
		t.Fatalf("wrong deduplication or retained ID: %+v", recent)
	}
	for _, name := range []string{"Shell sh", "Shell bash", "Shell zsh"} {
		other := o
		other.Agent = name
		recent = rememberRecent(recent, p, Branch{}, other)
	}
	if len(recent) != 3 || recent[2].Options.Agent != "Shell sh" {
		t.Fatal(recent)
	}
	recent = rememberRecent(recent, p, b, o)
	if err := saveRecent(recent); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(state, "rdpm", "recent-launches.json")
	body, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(body), testConversation) {
		t.Fatalf("session ID persisted: %s %v", body, err)
	}
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != 0600 {
		t.Fatalf("history permissions: %v %v", fi, err)
	}
	saved, err := loadRecent()
	if err != nil || len(saved) != 3 {
		t.Fatalf("loading history: %v %v", saved, err)
	}
	picker := newAgentPicker(defaultOptions(), true)
	picker.setBranches(Branch{}, []Branch{b})
	picker.setRecent(saved, p.Path)
	if picker.focus != agentFocusRecent || picker.recentIndex != 0 || picker.mode().agent != o.Agent {
		t.Fatal("previous configuration was not highlighted and applied")
	}
	if got, ok := picker.selectedBranch(); !ok || got != b {
		t.Fatal("saved branch not restored")
	}
	if _, ok := picker.accept(); ok || picker.focus != agentFocusID {
		t.Fatal("saved By ID mode must ask for ID")
	}
	picker.focus = agentFocusRecent
	picker.key("down")
	if picker.mode().agent != "Shell zsh" || picker.recentIndex != 1 {
		t.Fatal("recent arrow selection failed")
	}
	picker.key("\t")
	if picker.focus != agentFocusOptions {
		t.Fatal("Tab did not move to options")
	}
	picker.optionColumns = 2
	picker.key("right")
	if picker.option != 4 {
		t.Fatal("horizontal arrow did not move column")
	}
	picker.key(" ")
	if picker.options.GPU == saved[1].Options.GPU {
		t.Fatal("Space did not edit draft")
	}
	if saved[1].Options.GPU != recent[1].Options.GPU {
		t.Fatal("draft changed history")
	}
	fresh := newAgentPicker(defaultOptions(), true)
	fresh.setBranches(Branch{}, []Branch{b})
	fresh.setRecent(saved, "/other-project")
	if got, ok := fresh.selectedBranch(); !ok || got.Name != "" {
		t.Fatal("cross-project branch unexpectedly reused")
	}
	if !strings.Contains(recentBranchSummary(saved[0], "/other-project"), "keep current") {
		t.Fatal("wrong cross-project summary")
	}
}

func TestRecentPickerVisibleSections(t *testing.T) {
	o := defaultOptions()
	o.Agent = "Antigravity"
	p := newAgentPicker(o, true)
	p.setBranches(Branch{}, []Branch{{Name: "topic", Label: "topic"}})
	rec := rememberRecent(nil, Project{}, Branch{}, o)
	p.setRecent(rec, "")
	for _, size := range [][2]int{{120, 40}, {40, 15}, {32, 12}} {
		s := simulated(t, size[0], size[1])
		v := exampleView()
		v.modal, v.picker = "Agent", p
		renderUI(s, v)
		got := screenText(s)
		for _, want := range []string{"Recent configurations", "Use previous config", "┌", "└", "Tab edit"} {
			if !strings.Contains(got, want) {
				t.Fatalf("size %v missing %q:\n%s", size, want, got)
			}
		}
		p.key("\t")
		v.picker = p
		renderUI(s, v)
		got = screenText(s)
		if !strings.Contains(got, "Options") || !strings.Contains(got, "Space toggle") {
			t.Fatalf("size %v options not clear:\n%s", size, got)
		}
		p.key("backtab")
	}
}
