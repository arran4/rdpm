package rdpm

type agentMode struct {
	label string
	agent string
	id    bool
}

type agentRow struct {
	name  string
	modes []agentMode
}

// Rows are programs; columns contain only modes the program supports.
// Keep the existing Options.Agent values as the command-plan boundary.
var agentRows = []agentRow{
	{"Ask me", []agentMode{{"Choose later", "Ask me", false}}},
	{"Shell", []agentMode{{"Default", "Shell", false}, {"sh", "Shell sh", false}, {"bash", "Shell bash", false}, {"zsh", "Shell zsh", false}}},
	{"Antigravity", []agentMode{{"New", "Antigravity", false}, {"Continue", "Antigravity continue", false}, {"By ID", "Antigravity continue by ID", true}}},
	{"Codex", []agentMode{{"New", "Codex", false}, {"Resume", "Codex resume", false}, {"Latest", "Codex latest", false}, {"By ID", "Codex resume by ID", true}}},
	{"OpenCode", []agentMode{{"Server", "OpenCode server", false}}},
	{"AGY usage", []agentMode{{"Host", "AGY usage host", false}, {"Podman", "AGY usage podman", false}, {"Docker", "AGY usage docker", false}}},
}

const (
	agentFocusGrid = iota
	agentFocusID
	agentFocusOptions
	agentFocusBranch
	agentFocusRecent
)

// All edits stay in the draft until the dialog is accepted.
type agentPicker struct {
	options                 Options
	row, col, focus, option int
	input, message          string
	launch                  bool
	branches                []Branch
	branchIndex             int
	branchQuery             string
	recent                  []recentLaunch
	recentIndex             int
	projectPath             string
	optionColumns           int
}

func newAgentPicker(o Options, launch bool) agentPicker {
	p := agentPicker{options: o, launch: launch, input: o.SessionID, focus: agentFocusOptions}
	if launch && o.Agent == "Ask me" {
		p.row = 1 // Shell is the default launch; Ask me remains a preference.
		return p
	}
	for i, row := range agentRows {
		for j, mode := range row.modes {
			if mode.agent == o.Agent {
				p.row, p.col = i, j
				return p
			}
		}
	}
	return p
}

func (p agentPicker) mode() agentMode {
	return agentRows[p.row].modes[p.col]
}

func (p *agentPicker) moveFocus(back bool) {
	areas := []int{agentFocusOptions}
	if len(p.recent) > 0 {
		areas = append([]int{agentFocusRecent}, areas...)
	}
	if len(p.branches) > 0 {
		areas = append(areas, agentFocusBranch)
	}
	areas = append(areas, agentFocusGrid)
	if p.mode().id {
		areas = append(areas, agentFocusID)
	}
	for i, area := range areas {
		if area == p.focus {
			d := 1
			if back {
				d = -1
			}
			p.focus = areas[(i+d+len(areas))%len(areas)]
			return
		}
	}
	p.focus = agentFocusOptions
}

// Branch choices are a draft too. Keep the current selection even if Git
// no longer lists it; the existing explicit branch-switch error path handles
// stale refs on launch, rather than silently choosing a different branch.
func (p *agentPicker) setBranches(current Branch, branches []Branch) {
	p.branches = append([]Branch{{Label: "Keep current branch"}}, branches...)
	for i, b := range p.branches {
		if b.Name == current.Name && b.Remote == current.Remote {
			p.branchIndex = i
			return
		}
	}
	p.branches = append(p.branches, current)
	p.branchIndex = len(p.branches) - 1
}

func (p agentPicker) filteredBranches() []Branch {
	var result []Branch
	for _, b := range p.branches {
		if matches(b.Label, p.branchQuery) {
			result = append(result, b)
		}
	}
	return result
}

func (p agentPicker) selectedBranch() (Branch, bool) {
	branches := p.filteredBranches()
	if p.branchIndex < 0 || p.branchIndex >= len(branches) {
		return Branch{}, false
	}
	return branches[p.branchIndex], true
}

func (p *agentPicker) selectMode(row, col int) {
	if p.row != row {
		// A conversation ID belongs to one program, not another.
		p.input = ""
	}
	p.row, p.col = row, col
	p.message = ""
}

func (p *agentPicker) key(k string) {
	switch k {
	case "\t", "backtab":
		p.moveFocus(k == "backtab")
		return
	}
	switch p.focus {
	case agentFocusRecent:
		switch k {
		case "up", "left":
			p.selectRecent(max(0, p.recentIndex-1))
		case "down", "right":
			p.selectRecent(min(len(p.recent)-1, p.recentIndex+1))
		case " ":
			p.selectRecent(p.recentIndex)
		}
	case agentFocusGrid:
		switch k {
		case "up", "down":
			d := 1
			if k == "up" {
				d = -1
			}
			first := 0
			if p.launch {
				first = 1
			}
			row := max(first, min(len(agentRows)-1, p.row+d))
			p.selectMode(row, min(p.col, len(agentRows[row].modes)-1))
		case "left":
			p.selectMode(p.row, max(0, p.col-1))
		case "right":
			p.selectMode(p.row, min(len(agentRows[p.row].modes)-1, p.col+1))
		}
	case agentFocusID:
		switch k {
		case "\x7f", "\b":
			p.input = erase(p.input)
			p.message = ""
		default:
			if printableKey(k) {
				p.input += k
				p.message = ""
			}
		}
	case agentFocusBranch:
		switch k {
		case "up":
			p.branchIndex = max(0, p.branchIndex-1)
		case "down":
			p.branchIndex = max(0, min(len(p.filteredBranches())-1, p.branchIndex+1))
		case "\x7f", "\b":
			p.branchQuery = erase(p.branchQuery)
			p.branchIndex = 0
		default:
			if printableKey(k) {
				p.branchQuery += k
				p.branchIndex = 0
			}
		}
		p.message = ""
	case agentFocusOptions:
		switch k {
		case "up":
			p.option = (p.option + optionCount - 1) % optionCount
		case "down":
			p.option = (p.option + 1) % optionCount
		case "left", "right":
			if p.optionColumns == 2 {
				d := (optionCount + 1) / 2
				if k == "left" {
					d = -d
				}
				next := p.option + d
				if next >= 0 && next < optionCount {
					p.option = next
				}
			}
		case " ":
			toggleOption(&p.options, p.option)
		}
	}
}

func (p *agentPicker) accept() (Options, bool) {
	if _, usage := agyUsageRuntime(p.mode().agent); !usage && len(p.branches) > 0 {
		if _, ok := p.selectedBranch(); !ok {
			p.message = "Select a matching branch or clear the filter"
			p.focus = agentFocusBranch
			return Options{}, false
		}
	}
	o := p.options
	o.Agent, o.SessionID = p.mode().agent, ""
	if p.mode().id {
		id, err := sessionID(p.input)
		if err != nil {
			p.message = "Enter a valid " + agentRows[p.row].name + " session UUID"
			p.focus = agentFocusID
			return Options{}, false
		}
		o.SessionID = id
	}
	return o, true
}

// Apply only to the picker draft. Esc does not change the user's launch
// configuration or history, including when the latest recent choice is shown.
func (p *agentPicker) setRecent(recent []recentLaunch, path string) {
	p.recent, p.projectPath = recent, path
	if len(recent) > 0 {
		p.selectRecent(0)
		p.focus = agentFocusRecent
	}
}

func (p *agentPicker) selectRecent(index int) {
	if index < 0 || index >= len(p.recent) {
		return
	}
	p.recentIndex = index
	r := p.recent[index]
	p.options = r.Options
	p.input, p.message = "", ""
	for i, row := range agentRows {
		for j, mode := range row.modes {
			if mode.agent == p.options.Agent {
				p.row, p.col = i, j
			}
		}
	}
	p.branchQuery, p.branchIndex = "", 0
	if len(p.branches) > 0 && r.Path == p.projectPath && r.Branch.Name != "" {
		for i, branch := range p.branches {
			if branch.Name == r.Branch.Name && branch.Remote == r.Branch.Remote {
				p.branchIndex = i
				return
			}
		}
		// Retain the exact saved branch rather than silently launching a
		// different one. Existing explicit switch failure protects the run.
		p.branches = append(p.branches, r.Branch)
		p.branchIndex = len(p.branches) - 1
	}
}

func (p agentPicker) recentEdited() bool {
	if len(p.recent) == 0 {
		return false
	}
	r := p.recent[p.recentIndex]
	o := p.options
	o.Agent, o.SessionID = p.mode().agent, ""
	if o != r.Options {
		return true
	}
	if len(p.branches) == 0 || p.mode().agent == "Ask me" {
		return false
	}
	if _, usage := agyUsageRuntime(o.Agent); usage {
		return false
	}
	b, ok := p.selectedBranch()
	if !ok {
		return true
	}
	if r.Path != p.projectPath {
		return b.Name != ""
	}
	return b.Name != r.Branch.Name || b.Remote != r.Branch.Remote
}
