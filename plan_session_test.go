package rdpm

import (
	"reflect"
	"strings"
	"testing"
)

func TestCodexResumeByID(t *testing.T) {
	const id = "00000000-0000-4000-8000-000000000001"
	for _, engine := range []string{"podman", "docker"} {
		for _, yolo := range []bool{false, true} {
			o := defaultOptions()
			o.Engine, o.Agent, o.YOLO = engine, "Codex resume by ID", yolo
			o.SessionID = " " + id + " "
			want := []string{"--", "codex"}
			if yolo {
				want = append(want, "--dangerously-bypass-approvals-and-sandbox")
			}
			want = append(want, "resume", id)
			got, err := command(o)
			if err != nil || got.Bin != "run-dev-"+engine+".sh" || !reflect.DeepEqual(got.Args, want) {
				t.Errorf("%s YOLO=%t: got %+v, %v; want %v", engine, yolo, got, err, want)
			}
		}
	}
}

func TestInvalidCodexSessionID(t *testing.T) {
	for _, id := range []string{"", " ", "--last", "resume --last", "00000000-0000-4000-8000-00000000000z", "00000000-0000-4000-8000-000000000001; echo hi"} {
		o := defaultOptions()
		o.Agent, o.SessionID = "Codex resume by ID", id
		if _, err := command(o); err == nil {
			t.Errorf("accepted invalid session ID %q", id)
		}
	}
}

func TestCodexSessionDialogAndPreview(t *testing.T) {
	const id = "00000000-0000-4000-8000-000000000001"
	v := exampleView()
	v.modal = "Agent"
	v.options.Agent = "Codex resume by ID"
	v.picker = newAgentPicker(v.options, true)
	v.picker.focus = agentFocusID
	v.picker.input = id
	s := simulated(t, 100, 30)
	renderUI(s, v)
	if got := screenText(s); !strings.Contains(got, "Codex session ID") || !strings.Contains(got, id) || !strings.Contains(got, "Type/paste session UUID") {
		t.Fatal(got)
	}
	v.picker.input = "--last"
	if _, ok := v.picker.accept(); ok {
		t.Fatal("invalid ID accepted")
	}
	renderUI(s, v)
	if got := screenText(s); !strings.Contains(got, "Enter a valid Codex session UUID") {
		t.Fatal(got)
	}
	v.options.Agent, v.options.SessionID = "Codex resume by ID", id
	if got := strings.Join(preview(v), "\n"); !strings.Contains(got, "resume "+id) {
		t.Fatal(got)
	}
	v.options.Agent = "Codex latest"
	if got := strings.Join(preview(v), "\n"); strings.Contains(got, id) {
		t.Fatal(got)
	}
}
