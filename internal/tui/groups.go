package tui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// The header is a closed box (┌ ┐ └ ┘ │) at column 0, in the theme's
// frame-color-kfs: what is watched in its top border, inside the resources by
// their keys (each a chip with its name after it, wrapped when they do not fit),
// and the scopes in its bottom border. The footer has the keys that work the TUI
// itself. The header never dims and never dissolves:
//
//	┌ kfs ── ctx: dev ── ns: shop ── filter: none ──────── ● watching ┐  statusLine
//	│ F1 gitops  F2 deployments  …  F10 secrets                       │  keyLines
//	└───────────── 1 contexts  2 namespaces  3 filter  ctrl+d delete ┘  scopeItems
//	       … resources, change log …
//	       the TUI's own keys                                             footer

const footerLines = 1

func (m *model) header() []string {
	c := frameStyle("kfs") // the header never dims and never dissolves
	out := []string{m.statusLine()}
	for _, l := range m.keyLines() {
		out = append(out, boxRow(c, l, m.width))
	}
	return append(out, boxBottom(c, m.scopeItems(), m.width))
}

func (m *model) headerView() string { return strings.Join(m.header(), "\n") }

// headerLines is how many lines the header takes at the current width.
func (m *model) headerLines() int { return len(m.header()) }

// frameBar is the header's top border, a closed box: the top-left corner at
// column 0, the left items, the top rule filling to the right items, and the
// top-right corner at the end. Each item sits between the theme's header ends
// (frame-header-left/-right), and two rule characters separate them.
func frameBar(c lipgloss.Style, left, right []string, width int) string {
	if width < 2 {
		return ""
	}
	join := func(items []string) string {
		var parts []string
		for _, it := range items {
			parts = append(parts, c.Render(headerLeft)+it+c.Render(headerRight))
		}
		return strings.Join(parts, c.Render(ruleTop+ruleTop))
	}
	l, r := join(left), join(right)
	if lipgloss.Width(l)+lipgloss.Width(r)+2 > width-2 {
		r = "" // no room for both: keep the left, drop the right
	}
	fill := width - 2 - lipgloss.Width(l) - lipgloss.Width(r)
	if fill < 0 {
		return c.Render(cornerTL) + clip(l, width-2) + c.Render(cornerTR)
	}
	return c.Render(cornerTL) + l + c.Render(strings.Repeat(ruleTop, fill)) + r + c.Render(cornerTR)
}

// boxRow is a line inside the header's closed box: │ at each end, the text
// between padded to the inside width.
func boxRow(c lipgloss.Style, text string, width int) string {
	inner := max(0, width-2)
	line := clip(text, inner)
	return c.Render(sideLeft) + line + strings.Repeat(" ", max(0, inner-lipgloss.Width(line))) + c.Render(sideRight)
}

// boxBottom is the header's bottom border: └ at column 0, ─ filling to the
// items (the scopes) at the right, as in a section's bottom border, and ┘ at
// the end. Items that do not fit are clipped.
func boxBottom(c lipgloss.Style, items []string, width int) string {
	if width < 2 {
		return ""
	}
	inner := width - 2
	r := clip(" "+strings.Join(items, "  ")+" ", inner)
	return c.Render(cornerBL) + c.Render(strings.Repeat(ruleBottom, max(0, inner-lipgloss.Width(r)))) + r + c.Render(cornerBR)
}

// part is one entry of a header line and what separates it from the one
// before.
type part struct{ text, sep string }

const thinSep = "  "

// flow lays parts out after a space, wrapping before a part that does not
// fit in width.
func flow(parts []part, width int) []string {
	var lines []string
	line, w := " ", 1
	for i, p := range parts {
		pw := lipgloss.Width(p.text)
		sep := p.sep
		if i > 0 && w+lipgloss.Width(sep)+pw > width && w > 1 {
			lines = append(lines, line)
			line, sep = " ", ""
		} else if i == 0 {
			sep = ""
		}
		line += sep + p.text
		w = lipgloss.Width(line)
	}
	return append(lines, line)
}

// chip is a key on its ground, followed by what it does: plain while on,
// dim while off (a hidden resource).
func chip(key, name string, keyColor lipgloss.Color, on bool) string {
	k := lipgloss.NewStyle().Background(chipGround).Foreground(keyColor).Bold(true)
	n := plain
	if !on {
		k, n = k.Foreground(dim.GetForeground()).Bold(false), dim
	}
	return k.Render(" "+key+" ") + n.Render(" "+name)
}

// scope changes what the page shows, through a picker.
type scope struct {
	name, key string
	open      func(*model) tea.Cmd
}

func scopes() []scope {
	return []scope{
		{"contexts", "1", (*model).openContexts},
		{"namespaces", "2", (*model).openNamespaces},
		{"filter", "3", (*model).openFilter},
	}
}

// keyLines: every resource by its toggle key (F1, F2, …), dim while
// hidden.
func (m *model) keyLines() []string {
	var parts []part
	for i, k := range m.kinds {
		parts = append(parts, part{chip(keyLabel(sectionKey(i)), k.Name(), globalKey, m.page.shown(k)), thinSep})
	}
	return flow(parts, max(1, m.width-2))
}

// scopeItems are the scopes for the header's bottom border, their keys lit,
// the open one on the menu ground, followed by the general delete (which
// works on whatever row is selected, on any kind).
func (m *model) scopeItems() []string {
	open := ""
	if p, ok := m.top().(*pickerScreen); ok {
		open = p.scope
	}
	var out []string
	for _, s := range scopes() {
		st := plain
		if s.name == open {
			st = menu
		}
		out = append(out, marked(commandHint(s.name, s.key), st, globalKey))
	}
	return append(out, marked(commandHint("delete", m.deleteKey()), plain, globalKey))
}

// deleteKey is the key the general delete is bound to, for the menu label.
// It reads the every-section ("*") binding, the one every kind shares; the
// default is ctrl+d.
func (m *model) deleteKey() string {
	if ks := m.page.cfg.CommandKeys("*", "delete"); len(ks) > 0 {
		return ks[0]
	}
	return "ctrl+d"
}

// ---- footer: the TUI's own keys --------------------------------------------------

// tuiKey works the page itself: moves the selection, scrolls and resizes the
// change log, quits.
type tuiKey struct {
	keys  string            // space-separated
	match func(string) bool // or a pattern of keys
	hint  string            // in the footer; "" for the other half of a pair
	do    func(m *model, key string) tea.Cmd
}

func (t tuiKey) matches(key string) bool {
	if t.match != nil {
		return t.match(key)
	}
	return strings.Contains(" "+t.keys+" ", " "+key+" ")
}

func tuiKeys() []tuiKey {
	run := func(f func(m *model)) func(*model, string) tea.Cmd {
		return func(m *model, _ string) tea.Cmd { f(m); return nil }
	}
	page := func(m *model) int { return m.layout().body }
	return []tuiKey{
		{keys: "up k", hint: "[↑↓] move", do: run(func(m *model) { m.moveSelection(-1) })},
		{keys: "down j", do: run(func(m *model) { m.moveSelection(1) })},
		{keys: "pgup", do: run(func(m *model) { m.moveSelection(-page(m)) })},
		{keys: "pgdown", do: run(func(m *model) { m.moveSelection(page(m)) })},
		{keys: "home", do: run(func(m *model) { m.moveSelection(-1 << 30) })},
		{keys: "end", do: run(func(m *model) { m.moveSelection(1 << 30) })},
		{keys: "tab", hint: "[tab] next section", do: run(func(m *model) { m.moveSection(1) })},
		{keys: "shift+tab", do: run(func(m *model) { m.moveSection(-1) })},
		{keys: "q", hint: "[q/a] scroll changes", do: run(func(m *model) { m.changes.back++ })}, // the pane clamps it
		{keys: "a", do: run(func(m *model) { m.changes.back = max(0, m.changes.back-1) })},
		{keys: "+", hint: "[+/−] resize", do: run(func(m *model) { m.moveDivider(1) })},
		{keys: "-", do: run(func(m *model) { m.moveDivider(-1) })},
		{keys: "Q", hint: "[Q] quit", do: func(*model, string) tea.Cmd { return tea.Quit }},
		{keys: "esc", do: func(*model, string) tea.Cmd { return tea.Quit }},
	}
}

// tuiHints are the TUI keys' hints, for the footer.
func tuiHints() string {
	var hs []string
	for _, t := range tuiKeys() {
		if t.hint != "" {
			hs = append(hs, t.hint)
		}
	}
	return strings.Join(hs, "  ")
}

// footer is the keys of what is on screen (rendered), after a recent notice
// such as an error.
func (m *model) footer(keys string) string {
	if m.notice != "" && time.Since(m.noticeAt) < 6*time.Second {
		keys = yellow.Render(m.notice) + "  " + keys
	}
	return clip(keys, m.width)
}

// ---- items -----------------------------------------------------------------------

var plain = lipgloss.NewStyle()
