package rdpm

import (
	"reflect"
	"testing"
)

func TestAgentPermissionArguments(t *testing.T) {
	if !defaultOptions().YOLO {
		t.Fatal("YOLO should default on for the container launcher")
	}
	for _, engine := range []string{"podman", "docker"} {
		for _, agent := range []struct {
			name string
			bin  string
			flag string
			tail []string
		}{
			{"Codex", "codex", "--dangerously-bypass-approvals-and-sandbox", nil},
			{"Codex resume", "codex", "--dangerously-bypass-approvals-and-sandbox", []string{"resume"}},
			{"Codex latest", "codex", "--dangerously-bypass-approvals-and-sandbox", []string{"resume", "--last"}},
			{"Antigravity", "agy", "--dangerously-skip-permissions", nil},
			{"Antigravity continue", "agy", "--dangerously-skip-permissions", []string{"--continue"}},
		} {
			for _, yolo := range []bool{true, false} {
				o := defaultOptions()
				o.Engine, o.Agent, o.YOLO = engine, agent.name, yolo
				o.Persist, o.GPU = true, true
				want := []string{"--persist-container", "--gpu", "--", agent.bin}
				if yolo {
					want = append(want, agent.flag)
				}
				want = append(want, agent.tail...)
				got, err := command(o)
				if err != nil || got.Bin != "run-dev-"+engine+".sh" || !reflect.DeepEqual(got.Args, want) {
					t.Errorf("%s %s yolo=%t: got %+v, %v; want %v", engine, agent.name, yolo, got, err, want)
				}
				if note := yoloNote(o); note != "" {
					t.Errorf("unexpected permission warning: %s", note)
				}
			}
		}
	}
}

func TestYOLODoesNotChangeShellOrOpenCodeServer(t *testing.T) {
	for _, tt := range []struct {
		agent string
		want  []string
	}{
		{"Shell", nil},
		{"OpenCode server", []string{"--opencode", "--local"}},
	} {
		for _, yolo := range []bool{false, true} {
			o := defaultOptions()
			o.Agent, o.YOLO = tt.agent, yolo
			got, err := command(o)
			if err != nil || !reflect.DeepEqual(got.Args, tt.want) {
				t.Errorf("%s yolo=%t: got %+v, %v; want %v", tt.agent, yolo, got, err, tt.want)
			}
			if (yoloNote(o) != "") != (tt.agent == "OpenCode server" && yolo) {
				t.Errorf("%s yolo=%t: unexpected note %q", tt.agent, yolo, yoloNote(o))
			}
		}
	}
}
