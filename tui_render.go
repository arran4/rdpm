package rdpm

import (
	"os"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

type rect struct{ x, y, w, h int }

type palette struct {
	normal, accent, dim, border, selected, focused, warning tcell.Style
}

func styles(screen tcell.Screen) palette {
	base := tcell.StyleDefault
	p := palette{base, base.Bold(true), base, base, base.Reverse(true), base.Reverse(true).Bold(true), base.Bold(true)}
	if screen.Colors() >= 8 && os.Getenv("NO_COLOR") == "" {
		p.accent = base.Foreground(tcell.ColorAqua).Bold(true)
		p.border = base.Foreground(tcell.ColorTeal)
		p.dim = base.Foreground(tcell.ColorGray)
		p.warning = base.Foreground(tcell.ColorYellow).Bold(true)
	}
	return p
}

type canvas struct {
	screen tcell.Screen
	w, h   int
	p      palette
}

// text writes only complete terminal cells, clips to the supplied width,
// and attaches zero-width combining runes to their preceding base.
func (c canvas) text(x, y, limit int, s string, style tcell.Style) {
	if y < 0 || y >= c.h || x < 0 || x >= c.w || limit <= 0 {
		return
	}
	limit = min(limit, c.w-x)
	runes := []rune(safe(s))
	for i := 0; i < len(runes); {
		r := runes[i]
		i++
		n := runewidth.RuneWidth(r)
		if n <= 0 {
			continue
		}
		var combining []rune
		for i < len(runes) && runewidth.RuneWidth(runes[i]) == 0 {
			combining = append(combining, runes[i])
			i++
		}
		if n > limit {
			break
		}
		c.screen.SetContent(x, y, r, combining, style)
		x += n
		limit -= n
	}
}

func (c canvas) fill(r rect, style tcell.Style) {
	for y := max(0, r.y); y < min(c.h, r.y+r.h); y++ {
		for x := max(0, r.x); x < min(c.w, r.x+r.w); x++ {
			c.screen.SetContent(x, y, ' ', nil, style)
		}
	}
}

func (c canvas) panel(r rect, title string, focused bool) rect {
	if r.w < 2 || r.h < 2 {
		return rect{r.x, r.y, 0, 0}
	}
	style := c.p.border
	if focused {
		style = c.p.accent
	}
	c.text(r.x, r.y, r.w, "┌"+strings.Repeat("─", r.w-2)+"┐", style)
	for y := r.y + 1; y < r.y+r.h-1; y++ {
		c.text(r.x, y, 1, "│", style)
		c.text(r.x+r.w-1, y, 1, "│", style)
	}
	c.text(r.x, r.y+r.h-1, r.w, "└"+strings.Repeat("─", r.w-2)+"┘", style)
	if r.w > 4 {
		c.text(r.x+2, r.y, r.w-4, " "+title+" ", style)
	}
	return rect{r.x + 1, r.y + 1, r.w - 2, r.h - 2}
}

func (c canvas) row(r rect, offset int, s string, style tcell.Style) {
	if offset < 0 || offset >= r.h {
		return
	}
	c.fill(rect{r.x, r.y + offset, r.w, 1}, style)
	c.text(r.x, r.y+offset, r.w, s, style)
}

func renderUI(screen tcell.Screen, v uiView) {
	w, h := screen.Size()
	c := canvas{screen, w, h, styles(screen)}
	screen.Clear()
	screen.HideCursor()
	if w < 32 || h < 12 {
		c.text(0, 0, w, "RDPM — enlarge terminal", c.p.accent)
		c.text(0, 1, w, "Minimum 32×12 · Esc quits", c.p.normal)
		screen.Show()
		return
	}
	c.text(0, 0, w, "RDPM", c.p.accent)
	c.text(6, 0, w-6, v.root, c.p.dim)
	search := c.panel(rect{0, 1, w, 3}, "Search", v.focus == 0)
	c.row(search, 0, " "+v.query+"▏", c.p.normal)
	footer := 3
	if w < 65 {
		if v.message != "" && h >= 16 {
			footer = 4
		}
	} else if h < 20 {
		footer = 2
	}
	// The bottom rows remain reserved even when lists or modals overflow.
	content := rect{0, 4, w, h - 4 - footer}
	if w >= 94 && h >= 25 {
		c.wide(content, v)
	} else {
		c.compact(content, v)
	}
	c.footer(h-footer, v)
	if v.modal != "" {
		c.modal(v)
	}
	screen.Show()
}

func (c canvas) projects(r rect, v uiView) {
	inner := c.panel(r, projectHeading(v), v.focus == 0)
	if len(v.list) == 0 {
		c.row(inner, 0, " No matching projects", c.p.dim)
		return
	}
	first := max(0, v.index-inner.h+1)
	first = min(first, max(0, len(v.list)-inner.h))
	for i := first; i < len(v.list) && i < first+inner.h; i++ {
		p := v.list[i]
		mark := "  "
		style := c.p.normal
		if i == v.index {
			mark = "› "
			style = c.p.selected
			if v.focus == 0 {
				style = c.p.focused
			}
		}
		nameWidth := max(12, inner.w*45/100)
		if inner.w-nameWidth >= 10 {
			// Draw each column within its own cells, including wide runes.
			c.fill(rect{inner.x, inner.y + i - first, inner.w, 1}, style)
			c.text(inner.x, inner.y+i-first, nameWidth-1, mark+p.Name, style)
			statusStyle := style
			if i != v.index {
				statusStyle = c.p.dim
				status := displayStatus(v, p)
				if strings.Contains(status, " changes") || strings.Contains(status, "unavailable") {
					statusStyle = c.p.warning
				}
			}
			c.text(inner.x+nameWidth, inner.y+i-first, inner.w-nameWidth, displayStatus(v, p), statusStyle)
		} else {
			c.row(inner, i-first, mark+p.Name, style)
		}
	}
}

func (c canvas) details(r rect, v uiView) {
	inner := c.panel(r, "SELECTED PROJECT", false)
	c.row(inner, 0, " "+v.selected.Name, c.p.accent)
	c.row(inner, 1, " "+v.selected.Path, c.p.dim)
	status := displayStatus(v, v.selected)
	c.row(inner, 2, " "+status, c.p.normal)
	branch := "Keep current branch"
	if v.branch.Label != "" {
		branch = v.branch.Label
	}
	c.row(inner, 3, " Branch: "+branch, c.p.normal)
	c.row(inner, 4, " "+v.image+" · container "+v.container, c.p.dim)
}

func (c canvas) options(r rect, v uiView, columns int) {
	inner := c.panel(r, "LAUNCH OPTIONS · Tab / Space", v.focus == 1)
	labels := optionLabels(v.options)
	rows := (len(labels) + columns - 1) / columns
	first := 0
	// Scroll focused options in a short panel instead of hiding a toggle.
	if rows > inner.h && v.focus == 1 {
		columns = 1
		rows = len(labels)
		first = max(0, v.option-inner.h+1)
	}
	for i := first; i < len(labels); i++ {
		label := labels[i]
		col, row := (i-first)/rows, (i-first)%rows
		width := inner.w / columns
		x := inner.x + col*width
		if row >= inner.h {
			continue
		}
		style := c.p.normal
		if v.focus == 1 && i == v.option {
			style = c.p.focused
		}
		c.fill(rect{x, inner.y + row, width, 1}, style)
		c.text(x, inner.y+row, width, " "+label, style)
	}
	if rows < inner.h {
		c.row(inner, rows, " Enter / F10 — Launch", c.p.accent)
	}
}

func (c canvas) execution(r rect, v uiView) {
	inner := c.panel(r, "EXECUTION PREVIEW", false)
	steps := preview(v)
	if len(steps) > inner.h {
		if inner.h <= 0 {
			return
		}
		for i := 0; i < inner.h-1; i++ {
			c.row(inner, i, " "+steps[i], c.p.dim)
		}
		// Keep the actual launcher visible rather than letting earlier Git
		// operations consume the entire compact preview.
		c.row(inner, inner.h-1, " … "+steps[len(steps)-1], c.p.dim)
		return
	}
	for i, s := range steps {
		c.row(inner, i, " "+s, c.p.dim)
	}
}

func (c canvas) wide(r rect, v uiView) {
	previewH := min(6, max(3, len(preview(v))+2))
	mainH := r.h - previewH
	left := r.w * 53 / 100
	c.projects(rect{r.x, r.y, left, mainH}, v)
	right := rect{r.x + left, r.y, r.w - left, mainH}
	detailH := min(7, max(3, right.h-5))
	columns := 1
	if right.h-detailH < optionCount+3 {
		columns = 2
		detailH = max(3, right.h-7)
	}
	c.details(rect{right.x, right.y, right.w, detailH}, v)
	c.options(rect{right.x, right.y + detailH, right.w, right.h - detailH}, v, columns)
	c.execution(rect{r.x, r.y + mainH, r.w, previewH}, v)
}

func (c canvas) compact(r rect, v uiView) {
	columns := 2
	if r.w < 48 {
		columns = 1
	}
	optionH := (optionCount+columns-1)/columns + 3
	previewH := min(6, max(3, len(preview(v))+2))
	detailH := 3
	// On small screens give the focused panel priority, but never conceal
	// keyboard navigation or the currently selected option.
	if r.h < optionH+detailH+previewH+4 {
		detailH = 0
	}
	if r.h < optionH+previewH+4 {
		previewH = min(3, max(0, r.h-optionH-4))
		if previewH < 3 {
			previewH = 0
		}
	}
	if r.h < optionH+4 {
		if v.focus == 1 {
			c.options(r, v, columns)
		} else {
			c.projects(r, v)
		}
		return
	}
	listH := r.h - optionH - previewH - detailH
	c.projects(rect{r.x, r.y, r.w, listH}, v)
	y := r.y + listH
	if detailH > 0 {
		inner := c.panel(rect{r.x, y, r.w, detailH}, "SELECTED · "+v.selected.Name, false)
		c.row(inner, 0, " "+displayStatus(v, v.selected)+" · "+v.image+" · "+v.container, c.p.dim)
		y += detailH
	}
	c.options(rect{r.x, y, r.w, optionH}, v, columns)
	y += optionH
	if previewH > 0 {
		c.execution(rect{r.x, y, r.w, previewH}, v)
	}
}

func (c canvas) footer(y int, v uiView) {
	if c.w < 65 {
		c.text(0, y, c.w, "F2 Br F3 WT F4 Root F5 Ref", c.p.accent)
		c.text(0, y+1, c.w, "F6 New F7 Clone F8 Agent F9 Fetch", c.p.normal)
		c.text(0, y+2, c.w, "F10 Run Tab ↑↓ Space Esc Ctrl-C", c.p.normal)
		if y+3 < c.h {
			c.text(0, y+3, c.w, v.message, c.p.warning)
		} else if v.message != "" {
			c.fill(rect{6, 0, c.w - 6, 1}, c.p.normal)
			c.text(6, 0, c.w-6, v.message, c.p.warning)
		}
		return
	}
	c.text(0, y, c.w, "F2 Branch  F3 Worktree  F4 Root  F5 Refresh  F6 Empty  F7 Clone", c.p.accent)
	c.text(0, y+1, c.w, "F8 Agent  F9 Fetch  F10 Launch  ↑↓ Move  Tab Options  Esc Back", c.p.normal)
	if y+2 < c.h {
		message := v.message
		if message == "" {
			message = "Enter launch · Space toggle · Ctrl-C quit"
		}
		c.text(0, y+2, c.w, message, c.p.warning)
	} else if v.message != "" {
		c.text(0, y, c.w, v.message, c.p.warning)
	}
}

func (c canvas) modal(v uiView) {
	items := modalItems(v)
	listModal := v.modal == "Branch" || v.modal == "Worktree" || v.modal == "Agent"
	search := v.modal == "Branch"
	height := 6
	if listModal {
		height = min(c.h-2, max(6, len(items)+4))
		if search {
			height = min(c.h-2, height+1)
		}
	}
	width := min(c.w-2, 76)
	r := rect{(c.w - width) / 2, (c.h - height) / 2, width, height}
	c.fill(r, c.p.normal)
	title := v.modal
	if v.askLaunch && v.modal == "Agent" {
		title = "Choose agent to launch"
	}
	inner := c.panel(r, title, true)
	offset := 0
	if search {
		c.row(inner, offset, " Search: "+v.input+"▏", c.p.normal)
		offset++
	}
	if listModal {
		visible := max(0, inner.h-offset-2)
		first := max(0, v.modalIndex-visible+1)
		if len(items) == 0 {
			c.row(inner, offset, " No matching entries", c.p.dim)
		}
		for i := first; i < len(items) && i < first+visible; i++ {
			style := c.p.normal
			mark := "  "
			if i == v.modalIndex {
				style = c.p.focused
				mark = "› "
			}
			c.row(inner, offset+i-first, mark+items[i], style)
		}
	} else {
		c.row(inner, 0, " "+v.input+"▏", c.p.normal)
		if v.modal == "Codex session ID" {
			c.row(inner, 1, " Paste or type the session UUID", c.p.dim)
		}
	}
	c.row(inner, inner.h-2, " "+v.message, c.p.warning)
	c.row(inner, inner.h-1, " Enter Select / Confirm · Esc Cancel", c.p.accent)
}
