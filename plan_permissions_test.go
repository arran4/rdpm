package rdpm

import (
	"reflect"
	"testing"
)

func TestCodexPermissionArguments(t *testing.T) {
	if !defaultOptions().CodexYOLO {
		t.Fatal("Codex YOLO should default on for the container launcher")
	}
	for _, engine := range []string{"podman", "docker"} {
		for _, agent := range []struct {
			name string
			tail []string
		}{
			{"Codex", nil},
			{"Codex resume", []string{"resume"}},
			{"Codex latest", []string{"resume", "--last"}},
		} {
			for _, yolo := range []bool{true, false} {
				o := defaultOptions()
				o.Engine, o.Agent, o.CodexYOLO = engine, agent.name, yolo
				o.Persist, o.GPU = true, true
				want := []string{"--persist-container", "--gpu", "--", "codex"}
				if yolo {
					want = append(want, "--dangerously-bypass-approvals-and-sandbox")
				} else {
					want = append(want, "--sandbox", "workspace-write", "--ask-for-approval", "on-request")
				}
				want = append(want, agent.tail...)
				got, err := command(o)
				if err != nil || got.Bin != "run-dev-"+engine+".sh" || !reflect.DeepEqual(got.Args, want) {
					t.Errorf("%s %s yolo=%t: got %+v, %v; want %v", engine, agent.name, yolo, got, err, want)
				}
			}
		}
	}
}

func TestCodexPermissionDoesNotChangeOtherAgents(t *testing.T) {
	for _, tt := range []struct {
		agent string
		want  []string
	}{
		{"Shell", nil},
		{"Antigravity", []string{"--", "agy"}},
		{"Antigravity continue", []string{"--", "agy", "--continue"}},
		{"OpenCode server", []string{"--opencode", "--local"}},
	} {
		for _, yolo := range []bool{false, true} {
			o := defaultOptions()
			o.Agent, o.CodexYOLO = tt.agent, yolo
			got, err := command(o)
			if err != nil || !reflect.DeepEqual(got.Args, tt.want) {
				t.Errorf("%s yolo=%t: got %+v, %v; want %v", tt.agent, yolo, got, err, tt.want)
			}
		}
	}
}
