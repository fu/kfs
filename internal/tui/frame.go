package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/fu/kfs/internal/config"
)

// A resource is drawn as a plain block, in its theme color: a two-dash lead ──
// at column 0, its name, then each column header set over the column it labels,
// and a rule of ─ to the right edge closed by a ┐. Rows below are plain text
// with a │ at the right edge (no left side). The bottom is a line of ─ with, at
// the right the selected row's commands, then ── and the section's status,
// closed by a ┘:
//
//	── pods ─ name ── ready ── status ── … ──────────────────────┐
//	   1  web-7d4b9c6f5-x2k8q   1/1   ● running                  │
//	──────────────────── logs  shell  copy  delete ── 8 ●5 ●1 ●0 ┘
//
// A section that is not selected dims its frame and its bottom rule dissolves
// away towards column 0 (dissolve).
// The header (a closed box of ┌ ┐ └ ┘ │, see groups.go) never dims and never
// dissolves.

// The frame characters, from frame_style.yaml: the corners,
// the rules and sides, and the ends round the header's names (hl, hr) and
// round a section's name. Set by setFrameStyle.
var (
	cornerTL, cornerTR, cornerBL, cornerBR   string
	ruleTop, ruleBottom, sideLeft, sideRight string
	headerLeft, headerRight                  string
	resourceLeft, resourceRight              string
)

// setFrameStyle takes the frame characters. A corner, rule or side that is not
// one cell wide would break the layout, so it keeps the default.
func setFrameStyle(g config.FrameStyle) {
	d := config.DefaultFrameStyle()
	cell := func(s, def string) string {
		if lipgloss.Width(s) == 1 && !strings.ContainsAny(s, "\n\t") {
			return s
		}
		return def
	}
	cornerTL, cornerTR = cell(g.CornerTopLeft, d.CornerTopLeft), cell(g.CornerTopRight, d.CornerTopRight)
	cornerBL, cornerBR = cell(g.CornerBottomLeft, d.CornerBottomLeft), cell(g.CornerBottomRight, d.CornerBottomRight)
	ruleTop, ruleBottom = cell(g.Top, d.Top), cell(g.Bottom, d.Bottom)
	sideLeft, sideRight = cell(g.Left, d.Left), cell(g.Right, d.Right)
	headerLeft, headerRight = g.HeaderLeft, g.HeaderRight
	resourceLeft, resourceRight = g.HeaderResourceLeft, g.HeaderResourceRight
}

// sectionLead is what a section's top border starts with, up to its name.
func sectionLead() string { return ruleTop + ruleTop + resourceLeft }

// frameTop is the top border, width cells wide: the ── lead and the title, then
// each lower-case header, between the header ends (frame-header-left/-right),
// placed over the column it starts at (x counts from column 0 of the row's
// content, pushed right when the title is still in the way); headers that do
// not fit are left out. Then ─ to the last cell and a ┐.
func frameTop(c lipgloss.Style, title string, labels []label, width int) string {
	if width < 2 {
		return ""
	}
	var b strings.Builder
	pos := 0
	put := func(s string, st lipgloss.Style) {
		b.WriteString(st.Render(s))
		pos += lipgloss.Width(s)
	}
	put(sectionLead(), c) // the two-dash lead: the name does not start at column 0
	put(title, header)
	put(resourceRight, c)
	for _, l := range labels {
		txt := strings.ToLower(l.text)
		// The header sits over its column, its left end just before it; at
		// least one rule character separates it from what comes before.
		at := max(pos+1, l.x-lipgloss.Width(headerLeft))
		if at+lipgloss.Width(headerLeft+txt+headerRight) > width-1 {
			break
		}
		put(strings.Repeat(ruleTop, at-pos), c) // the rule runs up to the column
		put(headerLeft, c)
		put(txt, colHeader)
		put(headerRight, c)
	}
	if rest := width - 1 - pos; rest > 0 {
		put(strings.Repeat(ruleTop, rest), c)
	}
	put(cornerTR, c)
	return b.String()
}

// frameBottom is the bottom border, width cells wide: a rule from column 0,
// then at the right the selected row's commands, ── and the items (the
// section's status), and a ┘ at the end. When dissolves is set (an unselected
// section) the rule thins towards column 0 instead of running solid
// (dissolve). The rule keeps at least its ── lead; what does not fit goes:
// items from the end first, then the commands.
func frameBottom(c lipgloss.Style, cmds, items []string, width int, dissolves bool, seed uint64) string {
	if width < 1 {
		return ""
	}
	for {
		tail := ""
		if len(cmds) > 0 {
			tail = " " + strings.Join(cmds, "  ") + " "
		}
		if len(items) > 0 {
			if tail != "" {
				tail += c.Render(ruleBottom + ruleBottom)
			}
			tail += " " + strings.Join(items, "  ") + " "
		}
		if flen := width - 1 - lipgloss.Width(tail); flen >= 2 || tail == "" && flen >= 0 {
			mid := c.Render(strings.Repeat(ruleBottom, flen))
			if dissolves {
				mid = dissolve(c, flen, width, seed)
			}
			return mid + tail + c.Render(cornerBR)
		}
		switch {
		case len(items) > 0:
			items = items[:len(items)-1]
		case len(cmds) > 0:
			cmds = cmds[:len(cmds)-1]
		default:
			return c.Render(strings.Repeat(ruleBottom, max(0, width-1)) + cornerBR)
		}
	}
}

// dissolve is an unselected frame's bottom rule: a solid run of ─ from the
// middle (frame/2) to the right, thinning to gaps towards column 0 and vanishing
// there. It is not animated; seed keys
// the pattern so it changes only when a section is freshly left (see
// model.dissolveSeed). Only ─ and blanks: no other frame characters.
func dissolve(c lipgloss.Style, gap, frame int, seed uint64) string {
	half := max(1, frame/2)
	var b strings.Builder
	for j := 0; j < gap; j++ {
		if j >= half { // solid from the middle to the right
			b.WriteString(c.Render(ruleBottom))
			continue
		}
		p := float64(j+1) / float64(half) // 0 at column 0, 1 at the middle
		if float64(hash64(seed+uint64(j))%1_000_000)/1e6 > p {
			b.WriteString(" ") // a gap where the rule has dissolved
		} else {
			b.WriteString(c.Render(ruleBottom))
		}
	}
	return b.String()
}

// frameSeed is a section's dissolve seed, mixing a per-section base with a tick
// (0 for the seed a section starts with).
func frameSeed(kind string, tick uint64) uint64 {
	h := uint64(14695981039346656037) ^ tick
	for i := 0; i < len(kind); i++ {
		h ^= uint64(kind[i])
		h *= 1099511628211
	}
	return hash64(h)
}

// frameRow is a line inside a section's frame, width cells wide: its content,
// clipped and padded to the inside width, then the right side (frame-right),
// which joins the top-right corner to the bottom-right one. There is no left
// side: rows start at column 0, under the ── lead.
func frameRow(c lipgloss.Style, line string, width int) string {
	if width < 1 {
		return ""
	}
	inner := width - 1
	line = clip(line, inner)
	return line + strings.Repeat(" ", max(0, inner-lipgloss.Width(line))) + c.Render(sideRight)
}
