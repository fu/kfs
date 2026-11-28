package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// A resource is drawn as a plain block, in its theme color: a two-dash lead ──
// at column 0, its name, then each column header set over the column it labels,
// and a rule of ─ to the right edge closed by a ┐. Rows below are plain text.
// The bottom is a line of ─ with, at column 0 after ──, the selected row's
// commands on the left and the section's status on the right, closed by a ┘:
//
//	── pods ─ name ── ready ── status ── … ──────────────────────┐
//	   1  web-7d4b9c6f5-x2k8q   1/1   ● running
//	── logs  shell  copy  delete ──────────────── 8 ●5 ●1 ●0 ──┘
//
// A section that is not selected dims its frame and its bottom rule dissolves
// away towards column 0 (dissolve), where a selected row's commands would sit.
// The header (a closed box of ┌ ┐ └ ┘ │, see groups.go) never dims and never
// dissolves.

// frameTop is the top border, width cells wide: the ── lead and the title, then
// each lower-case header placed over the column it starts at (x counts from
// column 0 of the row's content, pushed right when the title is still in the
// way); headers that do not fit are left out. Then ─ to the last cell and a ┐.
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
	put("── ", c) // the two-dash lead: the name does not start at column 0
	put(title, header)
	for _, l := range labels {
		txt := strings.ToLower(l.text)
		at := max(pos+1, l.x) // clear the title by a space, else sit over the column
		if at+lipgloss.Width(txt) > width-1 {
			break
		}
		put(strings.Repeat("─", at-pos), c) // the rule runs up to the column
		put(txt, colHeader)
	}
	if rest := width - 1 - pos; rest > 0 {
		put(strings.Repeat("─", rest), c)
	}
	put("┐", c)
	return b.String()
}

// frameBottom is the bottom border, width cells wide: after the ── lead, the
// selected row's commands at column 0, the items at the right, ─ between, and a
// ┘ at the end. When dissolves is set (an unselected section) the rule thins
// towards column 0 instead of running solid (dissolve). What does not fit goes:
// items from the end first, then the commands.
func frameBottom(c lipgloss.Style, cmds, items []string, width int, dissolves bool, seed uint64) string {
	if width < 1 {
		return ""
	}
	for {
		head := ""
		if len(cmds) > 0 {
			head = "── " + strings.Join(cmds, "  ") + " "
		}
		tail := ""
		if len(items) > 0 {
			tail = " " + strings.Join(items, "  ") + " "
		}
		if flen := width - 1 - lipgloss.Width(head) - lipgloss.Width(tail); flen >= 0 {
			mid := c.Render(strings.Repeat("─", flen))
			if dissolves {
				mid = dissolve(c, flen, width, seed)
			}
			return head + mid + tail + c.Render("┘")
		}
		switch {
		case len(items) > 0:
			items = items[:len(items)-1]
		case len(cmds) > 0:
			cmds = cmds[:len(cmds)-1]
		default:
			return c.Render(strings.Repeat("─", max(0, width-1)) + "┘")
		}
	}
}

// dissolve is an unselected frame's bottom rule: a solid run of ─ from the
// middle (frame/2) to the right, thinning to gaps towards column 0 and vanishing
// there, where a selected row's commands appear. It is not animated; seed keys
// the pattern so it changes only when a section is freshly left (see
// model.dissolveSeed). Only ─ and blanks: no other frame characters.
func dissolve(c lipgloss.Style, gap, frame int, seed uint64) string {
	half := max(1, frame/2)
	var b strings.Builder
	for j := 0; j < gap; j++ {
		if j >= half { // solid from the middle to the right
			b.WriteString(c.Render("─"))
			continue
		}
		p := float64(j+1) / float64(half) // 0 at column 0, 1 at the middle
		if float64(hash64(seed+uint64(j))%1_000_000)/1e6 > p {
			b.WriteString(" ") // a gap where the rule has dissolved
		} else {
			b.WriteString(c.Render("─"))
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

// frameRow is a line inside the frame: plain text, clipped to the width. The
// frame has no side borders, so a row is just its content.
func frameRow(line string, width int) string {
	return clip(line, width)
}
