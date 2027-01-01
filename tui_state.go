package rdpm

import (
	"fmt"
	"strings"
)

const (
	optionFetch = iota
	optionPull
	optionEngine
	optionPersist
	optionGPU
	optionYOLO
	optionFailFastGit
	optionCount
)

// uiView is a read-only snapshot for rendering. Rendering does not execute
// Git commands, discover files, change selection or launch a session.
type uiView struct {
	root, query               string
	list                      []Project
	selected                  Project
	statuses                  map[string]string
	index, focus, option      int
	options                   Options
	branch                    Branch
	image, container, message string
	modal, input              string
	modalIndex                int
	branches                  []Branch
	worktrees                 []Project
	picker                    agentPicker
}

func optionLabels(o Options) [optionCount]string {
	check := func(on bool) string {
		if on {
			return "[x]"
		}
		return "[ ]"
	}
	return [optionCount]string{
		optionFetch:       check(o.Fetch) + " Fetch all",
		optionPull:        check(o.Pull) + " Pull ff-only",
		optionEngine:      "Engine: " + o.Engine,
		optionPersist:     check(o.Persist) + " Persistent container",
		optionGPU:         check(o.GPU) + " GPU",
		optionYOLO:        check(o.YOLO) + " YOLO mode",
		optionFailFastGit: check(o.FailFastGit) + " Fail fast on Git errors",
	}
}

// Both the main selector and the launch grid edit the same options.
func toggleOption(o *Options, opt int) {
	switch opt {
	case optionFetch:
		o.Fetch = !o.Fetch
	case optionPull:
		o.Pull = !o.Pull
	case optionEngine:
		if o.Engine == "podman" {
			o.Engine = "docker"
		} else {
			o.Engine = "podman"
		}
	case optionPersist:
		o.Persist = !o.Persist
	case optionGPU:
		o.GPU = !o.GPU
	case optionYOLO:
		o.YOLO = !o.YOLO
	case optionFailFastGit:
		o.FailFastGit = !o.FailFastGit
	}
}

func displayStatus(v uiView, p Project) string {
	if p.Path == "" {
		return "No project selected"
	}
	if s := v.statuses[p.Path]; s != "" {
		return s
	}
	return "checking…"
}

func preview(v uiView) []string {
	if runtime, ok := agyUsageRuntime(v.options.Agent); ok {
		step, _ := agyUsageStep(runtime)
		return []string{"No Git changes or workspace mount", formatStep(step)}
	}
	if v.selected.Path == "" {
		return []string{"Select a project to preview its launch."}
	}
	if v.selected.Kind == "worktree" {
		return []string{"Linked worktree launch is not supported; choose the main checkout."}
	}
	var result []string
	for _, s := range gitSteps(v.selected, v.branch, v.options) {
		result = append(result, formatStep(s))
	}
	if v.selected.Kind == "git" && v.options.Pull {
		result = append(result, formatStep(pullStep())+" (if upstream exists)")
	}
	o := v.options
	ask := o.Agent == "Ask me"
	if ask {
		o.Agent = "Shell"
	}
	if s, err := command(o); err == nil {
		line := formatStep(s)
		if ask {
			line += " [choose agent before launch]"
		}
		if note := yoloNote(o); note != "" {
			line += " [" + note + "]"
		}
		result = append(result, line)
	} else {
		result = append(result, err.Error())
	}
	return result
}

func formatStep(s Step) string {
	parts := []string{s.Bin}
	for _, arg := range s.Args {
		if strings.ContainsAny(arg, " \t\n'\"") {
			arg = "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"
		}
		parts = append(parts, arg)
	}
	return strings.Join(parts, " ")
}

func modalItems(v uiView) []string {
	var items []string
	switch v.modal {
	case "Branch":
		for _, b := range v.branches {
			if matches(b.Label, v.input) {
				items = append(items, b.Label)
			}
		}
	case "Worktree":
		for _, p := range v.worktrees {
			items = append(items, p.Path)
		}

	}
	return items
}

func projectHeading(v uiView) string {
	return fmt.Sprintf("PROJECTS (%d)", len(v.list))
}
