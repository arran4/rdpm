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
	{"Shell", []agentMode{{"Open", "Shell", false}}},
	{"Antigravity", []agentMode{{"New", "Antigravity", false}, {"Continue", "Antigravity continue", false}, {"By ID", "Antigravity continue by ID", true}}},
	{"Codex", []agentMode{{"New", "Codex", false}, {"Resume", "Codex resume", false}, {"Latest", "Codex latest", false}, {"By ID", "Codex resume by ID", true}}},
	{"OpenCode", []agentMode{{"Server", "OpenCode server", false}}},
}

const (
	agentFocusGrid = iota
	agentFocusID
	agentFocusOptions
)

// All edits stay in the draft until the dialog is accepted.
type agentPicker struct {
	options                 Options
	row, col, focus, option int
	input, message          string
	launch                  bool
}

// The main options panel includes the agent picker at index 3; do not
// recursively expose it in the picker itself.
var pickerOptions = []int{0, 1, 2, 4, 5, 6, 7}

func newAgentPicker(o Options, launch bool) agentPicker {
	p := agentPicker{options: o, launch: launch, input: o.SessionID}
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
	areas := []int{agentFocusGrid, agentFocusOptions}
	if p.mode().id {
		areas = []int{agentFocusGrid, agentFocusID, agentFocusOptions}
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
	p.focus = agentFocusGrid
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
	case agentFocusOptions:
		switch k {
		case "up":
			p.option = (p.option + len(pickerOptions) - 1) % len(pickerOptions)
		case "down":
			p.option = (p.option + 1) % len(pickerOptions)
		case " ":
			toggleOption(&p.options, pickerOptions[p.option])
		}
	}
}

func (p *agentPicker) accept() (Options, bool) {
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

func toggleOption(o *Options, opt int) {
	switch opt {
	case 0:
		o.Fetch = !o.Fetch
	case 1:
		o.Pull = !o.Pull
	case 2:
		if o.Engine == "podman" {
			o.Engine = "docker"
		} else {
			o.Engine = "podman"
		}
	case 4:
		o.Persist = !o.Persist
	case 5:
		o.GPU = !o.GPU
	case 6:
		o.YOLO = !o.YOLO
	case 7:
		o.FailFastGit = !o.FailFastGit
	}
}
