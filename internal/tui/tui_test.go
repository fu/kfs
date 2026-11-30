package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/charmbracelet/lipgloss"
	"github.com/fu/kfs/internal/config"

	"github.com/fu/kfs/internal/kube"
	"github.com/fu/kfs/internal/resources"
)

// listing is a kind that only lists refs.
type listing struct {
	resources.Resource
	refs []resources.Ref
}

func (l listing) Listed() []resources.Ref           { return l.refs }
func (l listing) Tag() string                       { return "po" }
func (l listing) Objects() []string                 { return []string{"Pod"} }
func (l listing) Available() bool                   { return true }
func (l listing) Ready() bool                       { return true }
func (l listing) Empty() string                     { return "" }
func (l listing) Columns() []resources.Column       { return nil }
func (l listing) Rows() []resources.Row             { return nil }
func (l listing) Indicators() []resources.Indicator { return nil }

func TestChangesAreTaggedByKind(t *testing.T) {
	m := &model{kinds: []resources.Resource{listing{}}}
	m.addEvent(eventMsg{e: kube.Event{Namespace: "ns", Kind: "Pod", Name: "web-1", Type: "Warning", Reason: "Unhealthy", Message: "probe failed", At: time.Now()}})
	m.addEvent(eventMsg{e: kube.Event{Namespace: "ns", Kind: "Job", Name: "agent-x", Reason: "Completed", Message: "Job completed", At: time.Now()}})
	kindHost{m, listing{}}.Log(resources.Change{At: time.Now(), Kind: resources.Added, Object: "web-2"})

	var lines []string
	for _, c := range m.changes.entries {
		lines = append(lines, changeLine(c))
	}
	out := strings.Join(lines, "\n")
	// A pod event gets the pods' tag and the bare name; a Job (no section)
	// is "ev" and keeps its kind; what a kind logs gets its tag.
	for _, want := range []string{"po  WARNING  web-1", "ev  EVENT    job/agent-x", "po  ADDED    web-2"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestKubeEventsInChangeLog(t *testing.T) {
	m := &model{}
	m.addEvent(eventMsg{e: kube.Event{Namespace: "ns", Kind: "Pod", Name: "a", Type: "Warning", Reason: "BackOff", Message: "Back-off restarting", At: time.Now()}})
	m.addEvent(eventMsg{e: kube.Event{Namespace: "ns", Kind: "Pod", Name: "a", Type: "Warning", Reason: "Unhealthy", Message: "Liveness probe failed", Count: 3, At: time.Now()}})
	m.addEvent(eventMsg{e: kube.Event{Namespace: "ns", Kind: "Deployment", Name: "web", Type: "Normal", Reason: "ScalingReplicaSet", Message: "Scaled up to 2", At: time.Now().Add(-time.Hour), Initial: true}})
	ev := m.changes.entries
	if len(ev) != 2 {
		t.Fatalf("BackOff is skipped, the rest kept: %+v", ev)
	}
	// Kept in time order: the hour-old event (history) comes first.
	if ev[0].Kind != resources.Event || ev[0].Tag != "ev" || ev[0].Object != "deployment/web" || ev[1].Detail != "Unhealthy: Liveness probe failed (×3)" {
		t.Errorf("unexpected events: %+v", ev)
	}
}

func TestFilterShowsOnlyEventsAboutListedObjects(t *testing.T) {
	m := &model{info: Info{Selector: "app=web"}, kinds: []resources.Resource{listing{refs: []resources.Ref{
		{Kind: "Pod", Namespace: "ns", Name: "web-7d4-x"},
		{Kind: "Deployment", Namespace: "ns", Name: "web"},
	}}}}
	for _, e := range []kube.Event{
		{Namespace: "ns", Kind: "Pod", Name: "web-7d4-x", Reason: "Pulled"},
		{Namespace: "ns", Kind: "ReplicaSet", Name: "web-7d4", Reason: "SuccessfulCreate"},
		{Namespace: "ns", Kind: "Deployment", Name: "web", Reason: "ScalingReplicaSet"},
		{Namespace: "ns", Kind: "Pod", Name: "web-6c1-old", Reason: "Killing"}, // an earlier pod of web
		{Namespace: "ns", Kind: "Deployment", Name: "db", Reason: "ScalingReplicaSet"},
		{Namespace: "ns", Kind: "Pod", Name: "db-0", Reason: "Pulled"},
	} {
		m.addEvent(eventMsg{e: e})
	}
	out := m.changes.view(10, 120, nil)
	if !strings.Contains(out, "changes (4)") || strings.Contains(out, "db") || !strings.Contains(out, "web-6c1-old") {
		t.Errorf("want the 4 events about web:\n%s", out)
	}
}

func TestTallEntryCanBeScrolledToItsFirstLine(t *testing.T) {
	c := changeLog{back: 25} // more than possible: the pane clamps it
	var items []string
	for i := 0; i < 17; i++ {
		items = append(items, "Deployment d"+fmt.Sprint(i)+" OutOfSync")
	}
	c.add(resources.Change{At: time.Now(), Kind: resources.State, Object: "shop", Detail: "auto-sync off", Items: items})
	c.add(resources.Change{At: time.Now(), Kind: resources.State, Object: "main-app"})
	out := c.view(10, 120, nil)
	if c.back != 9 { // 19 lines in total, 10 visible
		t.Fatalf("back clamped to %d, want 9", c.back)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 11 || !strings.Contains(lines[1], "STATE    shop") || !strings.Contains(lines[10], "d8 OutOfSync") {
		t.Fatalf("unexpected pane:\n%s", out)
	}
	if !strings.HasPrefix(lines[2], strings.Repeat(" ", changeIndent)+"· ") {
		t.Errorf("item line not indented under the entry: %q", lines[2])
	}
}

// Every kind toggles with an F-key and sorts with Shift+it, so those keys
// must not clash with each other, the scope menus, the page's own keys or
// the actions.
func TestPageKeysAreUnique(t *testing.T) {
	seen := map[string]string{}
	use := func(key, what string) {
		if other, dup := seen[key]; dup {
			t.Errorf("%s and %s share key %q", other, what, key)
		}
		seen[key] = what
	}
	for _, s := range scopes() {
		use(s.key, "menu "+s.name)
	}
	for _, t := range tuiKeys() {
		for _, k := range strings.Fields(t.keys) {
			use(k, "tui key")
		}
	}
	use(sortKey, "sort")
	for i, k := range registry() {
		if sectionKey(i) == "" {
			t.Errorf("section %s: no F-key left for it", k.Name())
		}
		use(sectionKey(i), "section "+k.Name())
		if len(k.Tag()) > 3 {
			t.Errorf("section %s: tag %q is longer than 3 letters", k.Name(), k.Tag())
		}
	}
	// The default commands' keys must not be page keys (those would win);
	// sections may reuse each other's command keys.
	page := seen
	for section, cmds := range config.Default().Commands {
		used := map[string]string{}
		for name, keys := range cmds {
			for _, key := range strings.Fields(keys) {
				if other, ok := page[key]; ok {
					t.Errorf("command %s/%s: key %q is %s", section, name, key, other)
				}
				if other, ok := used[key]; ok {
					t.Errorf("commands %s and %s of %s share key %q", other, name, section, key)
				}
				used[key] = name
			}
		}
	}
}

func TestSectionsFollowResourceOrder(t *testing.T) {
	cfg := config.Default()
	var names []string
	for _, k := range ordered(cfg, registry()) {
		names = append(names, k.Name())
	}
	if got := strings.Join(names, " "); got != strings.Join(cfg.ResourceOrder, " ") {
		t.Errorf("default order %q, want %q", got, cfg.ResourceOrder)
	}
	cfg.ResourceOrder = []string{"pods", "gitops"}
	names = nil
	for _, k := range ordered(cfg, registry()) {
		names = append(names, k.Name())
	}
	if got := strings.Join(names, " "); got != "pods gitops deployments replicasets services ingressroutes configmaps claims volumes secrets" {
		t.Errorf("pods and gitops on top: %q", got)
	}
}

func TestCommandsComeFromTheConfig(t *testing.T) {
	pods := podKind{rows: []resources.Row{{Key: "ns/a", Ref: resources.Ref{Kind: "Pod", Namespace: "ns", Name: "a"}}}}
	m := &model{kinds: []resources.Resource{pods}}
	m.page.cfg, m.page.selected = config.Default(), "pods/ns/a"

	var keys, hints []string
	for _, a := range m.actions() {
		keys = append(keys, a.key)
		if a.hint != "" {
			hints = append(hints, a.hint)
		}
	}
	// own (pods) first, then the general commands ("*"): describe (enter, no
	// hint), copy, delete. yaml has no default binding, so it is absent.
	if got := strings.Join(keys, " "); got != "l s f enter y ctrl+d" {
		t.Errorf("keys %q", got)
	}
	if got := strings.Join(hints, " "); got != "[l]ogs [s]hell [f]orward cop[y] [ctrl+d] delete" {
		t.Errorf("hints %q", got)
	}

	// Remapped: shell on x (not a letter of shell), previous-logs on p is
	// not offered by default but can be.
	m.page.cfg.Commands["pods"] = map[string]string{"shell": "x", "previous-logs": "p"}
	hints = nil
	for _, a := range m.actions() {
		hints = append(hints, a.hint)
	}
	if got := strings.Join(hints, " "); got != "[p]revious-logs [x] shell  cop[y] [ctrl+d] delete" { // describe on enter: empty hint
		t.Errorf("remapped hints %q", got)
	}
}

func TestMenuShowsDelete(t *testing.T) {
	m := &model{}
	m.page.cfg = config.Default()
	items := m.scopeItems()
	// The scopes (contexts, namespaces, filter) come first, then delete.
	if len(items) != 4 {
		t.Fatalf("menu items %d, want 4", len(items))
	}
	if got := ansi.Strip(items[len(items)-1]); got != "ctrl+d delete" {
		t.Errorf("last menu item %q, want %q", got, "ctrl+d delete")
	}
	// The label follows the general ("*") binding when it is rebound.
	m.page.cfg.Commands["*"]["delete"] = "x"
	if got := ansi.Strip(m.scopeItems()[len(m.scopeItems())-1]); got != "x delete" {
		t.Errorf("rebound menu label %q, want %q", got, "x delete")
	}
}

// TestSectionScrollKeepsFrameEdges: the selection reaching a section's edge
// keeps that frame's border in view (the bottom-border cut-off was the bug).
func TestSectionScrollKeepsFrameEdges(t *testing.T) {
	// One section: top border at line 0, five rows at 1–5, bottom at 6 (n=7).
	const top, selBottom, n, body = 0, 6, 7, 5
	// On the last row, the bottom border must be the window's last line.
	if off := sectionScroll(top, 5, selBottom, 0, body, n); off+body-1 != selBottom {
		t.Errorf("last row: offset %d cuts the frame (%d..%d, want it to end at %d)", off, off, off+body-1, selBottom)
	}
	// On the first row, the top border stays in view.
	if off := sectionScroll(top, 1, selBottom, 2, body, n); off > top {
		t.Errorf("first row: offset %d scrolls the top border off (want <= %d)", off, top)
	}
	// A section shorter than the window is shown whole from its top.
	if off := sectionScroll(0, 1, 2, 0, 5, 3); off != 0 {
		t.Errorf("fitting section: offset %d, want 0", off)
	}
}

func TestDividerMoves(t *testing.T) {
	m := &model{height: 40}
	key := func(k string) { m.pageKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}) }
	start := m.layout().changes // 12: a third of 40, at most 12
	key("+")
	key("+")
	if got := m.layout().changes; got != start+2 {
		t.Errorf("+ twice: %d lines, want %d", got, start+2)
	}
	for range 50 {
		key("+")
	}
	if l := m.layout(); l.body != 3 {
		t.Errorf("the sections keep 3 lines, got %d", l.body)
	}
	key("-") // one step back down, right away
	if l := m.layout(); l.body != 4 {
		t.Errorf("- after the limit moves at once, body %d", l.body)
	}
	for range 50 {
		key("-")
	}
	if got := m.layout().changes; got != 2 {
		t.Errorf("the change log keeps 2 lines, got %d", got)
	}
}

func TestSectionToggles(t *testing.T) {
	pods := toggleResource{name: "pods"}
	secrets := toggleResource{name: "secrets"}
	m := &model{kinds: []resources.Resource{pods, secrets}, started: map[string]bool{"pods": true, "secrets": true}}
	s := tea.KeyMsg{Type: tea.KeyF2}
	m.pageKey(s)
	if m.page.shown(secrets) || !m.page.shown(pods) {
		t.Fatal("F2 hides only the second (secrets) section")
	}
	if m.started["secrets"] {
		t.Fatal("hiding a section should stop it")
	}
	m.pageKey(s)
	if !m.page.shown(secrets) {
		t.Fatal("F2 again shows it again")
	}
}

// ` sorts the resource the selected row is in, and only that one.
func TestSortSelectedResource(t *testing.T) {
	row := func(k string) []resources.Row { return []resources.Row{{Key: k, Cells: []resources.Cell{{Text: k}}}} }
	pods := sortable{toggleResource{name: "pods"}, row("a")}
	secrets := sortable{toggleResource{name: "secrets"}, row("b")}
	m := &model{kinds: []resources.Resource{pods, secrets}}
	m.page.selected = "secrets/b"
	m.pageKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(sortKey)})
	if _, ok := m.page.sorts["secrets"]; !ok || len(m.page.sorts) != 1 {
		t.Fatalf("sorting sorts only the selected resource, got %v", m.page.sorts)
	}
}

type sortable struct {
	toggleResource
	rows []resources.Row
}

func (s sortable) Rows() []resources.Row { return s.rows }

// toggleResource is a minimal kind for toggle tests.
type toggleResource struct{ name string }

func (r toggleResource) Name() string                      { return r.name }
func (r toggleResource) Tag() string                       { return r.name[:2] }
func (r toggleResource) Objects() []string                 { return nil }
func (r toggleResource) Available() bool                   { return true }
func (r toggleResource) Ready() bool                       { return true }
func (r toggleResource) Start(resources.Host) tea.Cmd      { return nil }
func (r toggleResource) Stop()                             {}
func (r toggleResource) Update(tea.Msg) tea.Cmd            { return nil }
func (r toggleResource) Columns() []resources.Column       { return []resources.Column{{Title: "NAME"}} }
func (r toggleResource) Rows() []resources.Row             { return nil }
func (r toggleResource) Empty() string                     { return "" }
func (r toggleResource) Indicators() []resources.Indicator { return nil }
func (r toggleResource) Listed() []resources.Ref           { return nil }

func TestNarrowTableShrinksThenDrops(t *testing.T) {
	tb := table{
		cols: []resources.Column{
			{Title: "NAME", Middle: true, Shrink: true}, {Title: "CPU"}, {Title: "%CPU/R", Drop: 1},
		},
		rows: []resources.Row{{Key: "a", Cells: []resources.Cell{
			{Text: strings.Repeat("x", 40) + "-hash"}, {Text: "10m"}, {Text: "50%"},
		}}},
		number: true,
	}
	hdr, lines := tb.lines("", 50)
	if !strings.Contains(hdr, "%CPU/R") || !strings.Contains(lines[0], "…") || !strings.Contains(lines[0], "-hash") {
		t.Errorf("at 50 the name shrinks in the middle and all columns stay:\n%s\n%s", hdr, lines[0])
	}
	hdr, _ = tb.lines("", 40)
	if strings.Contains(hdr, "%CPU/R") || !strings.HasPrefix(hdr, "#") {
		t.Errorf("at 40 %%CPU/R is dropped, # stays: %q", hdr)
	}
	for _, l := range lines {
		if w := lipgloss.Width(l); w > 50 {
			t.Errorf("line wider than 50: %d", w)
		}
	}
}

func TestHintsDropTheBrackets(t *testing.T) {
	got := hints("s[h]ell  [esc] back")
	if strings.ContainsAny(got, "[]") || !strings.Contains(got, "h") || !strings.Contains(got, "esc") {
		t.Errorf("hints rendered %q", got)
	}
}

func TestWrapBreaksLongValues(t *testing.T) {
	long := strings.Repeat("QUJDREVGR0g=", 30) // a base64 blob without spaces
	lines := wrap(long, 60, 4, 4)
	if len(lines) < 6 {
		t.Fatalf("want the value spread over several lines, got %d", len(lines))
	}
	var joined string
	for _, l := range lines {
		if w := len([]rune(l)); w > 60 {
			t.Errorf("line wider than 60: %d", w)
		}
		if !strings.HasPrefix(l, "    ") {
			t.Errorf("continuation not indented: %q", l)
		}
		joined += strings.TrimSpace(l)
	}
	if joined != long {
		t.Error("wrapping changed the value")
	}
}

func TestViewerShowsSecretValues(t *testing.T) {
	s := &viewerScreen{v: &resources.Viewer{Title: "secret x"}, cancel: func() {}}
	s.update(viewerLineMsg{s, resources.Line{Text: "password", Indent: 2}})
	s.update(viewerLineMsg{s, resources.Line{Text: "hunter2", Indent: 4}})
	if out := s.view(80, 10); !strings.Contains(out, "hunter2") || strings.Contains(s.hints(), "reveal") {
		t.Fatalf("values are shown straight away:\n%s", out)
	}
}

func pageWith(width int, kinds ...resources.Resource) *model {
	m := &model{kinds: kinds, started: map[string]bool{}, width: width, height: 20, info: Info{Refresh: time.Second}}
	m.page.cfg = config.Default()
	m.changes.rail.window = time.Minute
	return m
}

func plainText(s string) string { return ansi.Strip(s) }

// Scrolling back up to a section's first row brings its title and column
// header back too.
func TestScrollingUpShowsTheSectionTitle(t *testing.T) {
	var rows []string
	for i := range 40 {
		rows = append(rows, fmt.Sprint("p", i))
	}
	m := pageWith(80, rowsKind{name: "pods", rows: rows})
	m.View()
	for range 40 {
		m.moveSelection(1)
		m.View()
	}
	for range 40 {
		m.moveSelection(-1)
		m.View()
	}
	if out := plainText(m.View()); !strings.Contains(out, sectionLead()+"pods") {
		t.Errorf("the title and its rule are scrolled off:\n%s", out)
	}
}

// Header lines that do not fit wrap, and the page gives them the room.
func TestHeaderWraps(t *testing.T) {
	var kinds []resources.Resource
	for _, n := range []string{"gitops", "deployments", "replicasets", "pods", "services", "ingressroutes"} {
		kinds = append(kinds, rowsKind{name: n})
	}
	m := pageWith(50, kinds...)
	if n := m.headerLines(); n < 4 {
		t.Fatalf("at 50 columns the sections line should wrap, got %d header lines", n)
	}
	out := plainText(m.View())
	first := strings.TrimLeft(strings.SplitN(out, "\n", 2)[0], " ")
	if !strings.Contains(first, "kfs") || !strings.Contains(first, "ctx:") || !strings.HasSuffix(first, cornerTR) {
		t.Errorf("the header opens with kfs and the context in its top border:\n%s", out)
	}
	words := strings.Join(strings.Fields(out), " ")
	for _, n := range []string{"F1 gitops", "F6 ingressroutes", "1 contexts"} {
		if !strings.Contains(words, n) {
			t.Errorf("%q is cut off:\n%s", n, out)
		}
	}
	if lines := strings.Split(out, "\n"); len(lines) != m.height {
		t.Errorf("the page is %d lines, want %d", len(lines), m.height)
	}
}

func TestShade(t *testing.T) {
	for _, tc := range []struct {
		c    string
		f    float64
		want string
	}{
		{"#00e5ff", 1, "#00e5ff"},
		{"#00e5ff", 0.5, "#007380"},
		{"#808080", 3, "#ffffff"}, // brighter clamps
		{"39", 0.5, "39"},         // ANSI numbers stay
	} {
		if got := string(shade(tc.c, tc.f)); got != tc.want {
			t.Errorf("shade(%s, %v) = %s, want %s", tc.c, tc.f, got, tc.want)
		}
	}
}

// Column headers in a section's top border sit between the header ends, the
// header text still over its column.
func TestFrameTopHeaderEnds(t *testing.T) {
	defer setFrameStyle(config.DefaultFrameStyle())
	labels := []label{{text: "READY", x: 20}, {text: "STATUS", x: 30}}
	for _, ends := range [][2]string{{" ", " "}, {"┤", "├"}} {
		fs := config.DefaultFrameStyle()
		fs.HeaderLeft, fs.HeaderRight = ends[0], ends[1]
		setFrameStyle(fs)
		out := plainText(frameTop(lipgloss.NewStyle(), "pods", labels, 60))
		for _, l := range labels {
			want := ends[0] + strings.ToLower(l.text) + ends[1]
			i := strings.Index(out, want)
			if i < 0 || lipgloss.Width(out[:i])+lipgloss.Width(ends[0]) != l.x {
				t.Errorf("ends %q: %q not over column %d:\n%s", ends, want, l.x, out)
			}
		}
		if lipgloss.Width(out) != 60 {
			t.Errorf("ends %q: width %d:\n%s", ends, lipgloss.Width(out), out)
		}
	}
}
