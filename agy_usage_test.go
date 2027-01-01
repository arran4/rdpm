package rdpm

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestAGYUsagePlans(t *testing.T) {
	for _, runtime := range []string{"host", "podman", "docker"} {
		o := defaultOptions()
		o.Agent = "AGY usage " + runtime
		o.Fetch, o.Pull, o.Persist, o.GPU, o.YOLO = true, true, true, true, true
		o.SessionID = testConversation
		want := Step{"agy", []string{"usage"}}
		if runtime != "host" {
			want = Step{"run-dev-" + runtime + ".sh", []string{"--ephemeral-container", "--no-workspace-mount", "--", "agy", "usage"}}
		}
		got, err := command(o)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: %+v %v, want %+v", runtime, got, err, want)
		}
		text := strings.Join(preview(uiView{options: o}), "\n")
		if !strings.Contains(text, formatStep(want)) || strings.Contains(text, "git fetch") {
			t.Fatalf("wrong preview: %s", text)
		}
		p := newAgentPicker(o, true)
		p.setBranches(Branch{}, []Branch{{Name: "main", Label: "main"}})
		p.branchQuery = "missing"
		if _, ok := p.accept(); !ok {
			t.Fatal("usage should ignore project branch selection")
		}
	}
	if _, err := agyUsageStep("invalid"); err == nil {
		t.Fatal("unknown runtime accepted")
	}
}

func TestAGYUsageInvocation(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	t.Setenv("SANDBOX_NAME", "")
	log := filepath.Join(home, "invocation")
	t.Setenv("TEST_LOG", log)
	fake := "#!/bin/sh\n" +
		"printf '%s\\n' \"$PWD\" \"$SANDBOX_NAME\" \"$@\" > \"$TEST_LOG\"\n"
	for _, exe := range []string{"agy", "run-dev-podman.sh", "run-dev-docker.sh"} {
		if err := os.WriteFile(filepath.Join(bin, exe), []byte(fake), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		runtime, project, sandbox string
		args                      []string
	}{
		{"host", "/nonexistent/project", "", []string{"usage"}},
		{"podman", "/nonexistent/project", "project", []string{"--ephemeral-container", "--no-workspace-mount", "--", "agy", "usage"}},
		{"docker", "", "rdpm-agy-usage", []string{"--ephemeral-container", "--no-workspace-mount", "--", "agy", "usage"}},
	} {
		o := defaultOptions()
		o.Agent = "AGY usage " + tt.runtime
		if err := execute(Project{Path: tt.project, Kind: "worktree"}, Branch{Name: "never-switch"}, o, nil); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(log)
		want := strings.Join(append([]string{home, tt.sandbox}, tt.args...), "\n") + "\n"
		if err != nil || string(got) != want {
			t.Fatalf("%s: %q, %v; want %q", tt.runtime, got, err, want)
		}
	}
	t.Setenv("SANDBOX_NAME", "existing-auth")
	if err := executeAGYUsage("/nonexistent/project", "podman"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(log)
	if !strings.Contains(string(got), "\nexisting-auth\n") {
		t.Fatal("explicit auth volume was not reused")
	}
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte("#!/bin/sh\nexit 7\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := executeAGYUsage("", "host"); err == nil || !strings.Contains(err.Error(), "exit status 7") {
		t.Fatalf("native auth/error should be visible, no fallback: %v", err)
	}
	if err := os.Remove(filepath.Join(bin, "agy")); err != nil {
		t.Fatal(err)
	}
	if err := executeAGYUsage("", "host"); err == nil {
		t.Fatal("missing AGY accepted")
	}
}
