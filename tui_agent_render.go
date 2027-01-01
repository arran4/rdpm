package rdpm

import (
	"fmt"

	"github.com/mattn/go-runewidth"
)

func (c canvas) agentModal(p agentPicker) {
	height, width := min(c.h-2, 22), min(c.w-2, 76)
	r := rect{(c.w - width) / 2, (c.h - height) / 2, width, height}
	c.fill(r, c.p.normal)
	title := "Choose agent"
	if p.launch {
		title = "Choose agent to launch"
	}
	inner := c.panel(r, title, true)
	body := rect{inner.x, inner.y, inner.w, inner.h - 3}
	first := 0
	if p.launch {
		first = 1
	}
	gridH := len(agentRows) - first
	idH := 0
	if p.mode().id {
		idH = 2
	}
	cols := 2
	if body.w < 56 {
		cols = 1
	}
	optionsH := (optionCount + cols - 1) / cols
	branchH := 0
	if len(p.branches) > 0 {
		branchH = 3
	}
	// A short terminal shows the focused section, with Tab always
	// reaching the remaining sections. Never hide the focused control.
	if body.h >= gridH+idH+1+optionsH+branchH {
		c.row(body, 0, " Options", c.p.accent)
		c.agentOptions(rect{body.x, body.y + 1, body.w, optionsH}, p, cols)
		y := body.y + 1 + optionsH
		if branchH > 0 {
			c.agentBranch(rect{body.x, y, body.w, branchH}, p)
			y += branchH
		}
		c.agentGrid(rect{body.x, y, body.w, gridH}, p, first)
		y += gridH
		if idH > 0 {
			c.agentID(rect{body.x, y, body.w, idH}, p)
		}
	} else {
		switch p.focus {
		case agentFocusOptions:
			c.row(body, 0, " "+p.mode().agent+" · Options", c.p.accent)
			c.agentOptions(rect{body.x, body.y + 1, body.w, body.h - 1}, p, cols)
		case agentFocusBranch:
			c.agentBranch(body, p)
		case agentFocusID:
			c.row(body, 0, " "+p.mode().agent, c.p.accent)
			c.agentID(rect{body.x, body.y + 1, body.w, body.h - 1}, p)
		default:
			if idH > 0 && body.h > gridH {
				c.agentGrid(rect{body.x, body.y, body.w, body.h - 1}, p, first)
				c.row(body, body.h-1, " Tab to enter session ID", c.p.dim)
			} else {
				c.agentGrid(body, p, first)
			}
		}
	}
	note := p.message
	if note == "" {
		o := p.options
		o.Agent = p.mode().agent
		if _, usage := agyUsageRuntime(o.Agent); usage {
			note = "Usage only; project launch options ignored"
		} else if yoloNote(o) != "" {
			note = "YOLO unavailable for OpenCode"
		}
	}
	c.row(inner, inner.h-3, " "+note, c.p.warning)
	hint := " ↑↓ Program  ←→ Mode"
	switch p.focus {
	case agentFocusID:
		hint = " Type/paste session UUID"
	case agentFocusBranch:
		hint = " ↑↓ Branch  Type to filter"
	case agentFocusOptions:
		hint = " ↑↓ Move  Space toggle"
	}
	c.row(inner, inner.h-2, hint, c.p.dim)
	if p.launch {
		c.row(inner, inner.h-1, " Tab fields · Enter run · Esc", c.p.accent)
	} else {
		c.row(inner, inner.h-1, " Tab fields · Enter set · Esc", c.p.accent)
	}
}

func (c canvas) agentGrid(r rect, p agentPicker, start int) {
	first := max(start, p.row-r.h+1)
	for i := first; i < len(agentRows) && i < first+r.h; i++ {
		row := agentRows[i]
		y := r.y + i - first
		selected := i == p.row
		mark := "  "
		if selected {
			mark = "› "
		}
		labelWidth := 15
		if r.w >= 64 {
			c.text(r.x, y, labelWidth, mark+row.name, c.p.normal)
			colWidth := (r.w - labelWidth) / 4
			for j, mode := range row.modes {
				style := c.p.normal
				if selected && j == p.col {
					style = c.p.selected
					if p.focus == agentFocusGrid {
						style = c.p.focused
					}
				}
				x := r.x + labelWidth + j*colWidth
				c.fill(rect{x, y, colWidth - 1, 1}, style)
				c.text(x, y, colWidth-1, " "+mode.label, style)
			}
		} else {
			// Narrow layouts show one cell per program, with the mode
			// position and horizontal navigation retained.
			col := 0
			style := c.p.normal
			if selected {
				col, style = p.col, c.p.selected
				if p.focus == agentFocusGrid {
					style = c.p.focused
				}
			}
			c.text(r.x, y, labelWidth, mark+row.name, c.p.normal)
			c.fill(rect{r.x + labelWidth, y, r.w - labelWidth, 1}, style)
			mode := row.modes[col].label
			if len(row.modes) > 1 {
				mode = fmt.Sprintf("%s %d/%d", mode, col+1, len(row.modes))
			}
			c.text(r.x+labelWidth, y, r.w-labelWidth, mode, style)
		}
	}
}

func (c canvas) agentBranch(r rect, p agentPicker) {
	c.row(r, 0, " Branch", c.p.accent)
	style := c.p.normal
	if p.focus == agentFocusBranch {
		style = c.p.focused
	}
	c.row(r, 1, " Filter: "+p.branchQuery+"▏", style)
	label := "No matching branch"
	if b, ok := p.selectedBranch(); ok {
		label = fmt.Sprintf("%s (%d/%d)", b.Label, p.branchIndex+1, len(p.filteredBranches()))
	}
	c.row(r, 2, " › "+label, style)
}

func (c canvas) agentID(r rect, p agentPicker) {
	c.row(r, 0, " "+agentRows[p.row].name+" session ID", c.p.dim)
	style := c.p.normal
	if p.focus == agentFocusID {
		style = c.p.focused
	}
	// Keep the editable tail and cursor visible on a narrow terminal.
	input := p.input
	for runewidth.StringWidth(input) > max(0, r.w-3) {
		rs := []rune(input)
		input = string(rs[1:])
	}
	c.row(r, 1, " "+input+"▏", style)
}

func (c canvas) agentOptions(r rect, p agentPicker, columns int) {
	labels := optionLabels(p.options)
	rows := (optionCount + columns - 1) / columns
	first := 0
	if rows > r.h {
		columns, rows = 1, optionCount
		first = max(0, p.option-r.h+1)
	}
	for i := first; i < optionCount; i++ {
		col, row := (i-first)/rows, (i-first)%rows
		if row >= r.h {
			continue
		}
		width := r.w / columns
		x := r.x + col*width
		style := c.p.normal
		if p.focus == agentFocusOptions && i == p.option {
			style = c.p.focused
		}
		c.fill(rect{x, r.y + row, width, 1}, style)
		c.text(x, r.y+row, width, " "+labels[i], style)
	}
}
