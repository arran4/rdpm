package rdpm

import (
	"fmt"

	"github.com/mattn/go-runewidth"
)

func agentOptionColumns(w, h int) int {
	if min(w-2, 96)-6 >= 56 && min(h-2, 35)-7 >= (optionCount+1)/2 {
		return 2
	}
	return 1
}

func (c canvas) agentModal(p agentPicker) {
	height, width := min(c.h-2, 35), min(c.w-2, 96)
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
	cols := agentOptionColumns(c.w, c.h)
	type section struct {
		focus, height int
		title         string
		draw          func(rect)
	}
	var sections []section
	if len(p.recent) > 0 {
		sections = append(sections, section{agentFocusRecent, len(p.recent) + 4, "Recent configurations", func(r rect) { c.agentRecent(r, p) }})
	}
	sections = append(sections, section{agentFocusOptions, (optionCount+cols-1)/cols + 2, "Options", func(r rect) { c.agentOptions(r, p, cols) }})
	if len(p.branches) > 0 {
		sections = append(sections, section{agentFocusBranch, 5, "Branch", func(r rect) { c.agentBranch(r, p) }})
	}
	sections = append(sections, section{agentFocusGrid, len(agentRows) - first + 2, "Program / mode", func(r rect) { c.agentGrid(r, p, first) }})
	if p.mode().id {
		sections = append(sections, section{agentFocusID, 4, "Session ID", func(r rect) { c.agentID(r, p) }})
	}
	// Every Tab section has a visible box. Compact terminals show the
	// focused section only, so it always has space for its controls.
	required := 0
	for _, s := range sections {
		required += s.height
	}
	y := body.y
	for _, s := range sections {
		focused := p.focus == s.focus
		if required > body.h && !focused {
			continue
		}
		h := s.height
		if required > body.h {
			h = body.h
		}
		sectionBody := c.panel(rect{body.x, y, body.w, h}, s.title, focused)
		s.draw(sectionBody)
		y += h
	}
	note := p.message
	if note == "" && p.recentEdited() {
		note = "Draft edited; Space in Recent restores selection"
	}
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
	case agentFocusRecent:
		hint = " ↑↓ Choose · Tab edit"
	case agentFocusID:
		hint = " Type/paste session UUID"
	case agentFocusBranch:
		hint = " ↑↓ Branch  Type to filter"
	case agentFocusOptions:
		hint = " Arrows move · Space toggle"
	}
	c.row(inner, inner.h-2, hint, c.p.dim)
	if p.launch {
		c.row(inner, inner.h-1, " Tab fields · Enter run · Esc", c.p.accent)
	} else {
		c.row(inner, inner.h-1, " Tab fields · Enter set · Esc", c.p.accent)
	}
}

func (c canvas) agentRecent(r rect, p agentPicker) {
	if r.h <= 0 || len(p.recent) == 0 {
		return
	}
	listH := min(len(p.recent), max(1, r.h-2))
	first := max(0, p.recentIndex-listH+1)
	for i := first; i < len(p.recent) && i < first+listH; i++ {
		record := p.recent[i]
		label := fmt.Sprintf("Recent %d", i+1)
		if i == 0 {
			label = "Use previous config"
		}
		style := c.p.normal
		if i == p.recentIndex {
			label = "› " + label
			style = c.p.selected
			if p.focus == agentFocusRecent {
				style = c.p.focused
			}
		}
		if r.w < 56 {
			c.row(r, i-first, label, style)
		} else {
			c.row(r, i-first, label+" · "+record.Options.Agent+" / "+record.Options.Engine, style)
		}
	}
	record := p.recent[p.recentIndex]
	summary := recentSummary(record)
	if r.w < 56 {
		c.row(r, listH, record.Options.Agent+" / "+record.Options.Engine, c.p.dim)
		c.row(r, listH+1, "Tab: full options & branch", c.p.dim)
	} else {
		c.row(r, listH, summary, c.p.dim)
		c.row(r, listH+1, recentBranchSummary(record, p.projectPath), c.p.dim)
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
