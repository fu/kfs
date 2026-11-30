// Package config is kfs' YAML files in ~/.config/kfs: config.yaml, the
// commands and the state kfs comes back to (hidden sections and rows, the
// last namespace per context), and theme.yaml, the colors. The defaults are
// default.yaml and theme.yaml, compiled in.
package config

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Version is the file format this kfs writes: one more than the upgrades.
// When a release changes what a file should have (a new key, a new default
// command), add an upgrade and bump it.
//
//	1  version, sections, resource_order, hide, commands, status, layout,
//	   rail, namespaces, colors
//	2  commands "*": copy on y
//	3  colors move to theme.yaml; keys like k9s: describe on enter, pods
//	   shell s, forward f, logs l only, secrets open x
//	4  secrets: open is now extract (values shown straight away)
//	5  delete is general ("*"): ctrl+d deletes any kind, not just pods
const Version = 5

// upgrades bring a file from one version to the next: upgrades[0] takes a
// version 1 file to 2. Each changes only what the user has not set.
var upgrades = []func(c *Config){
	func(c *Config) { c.offerCommand("*", "copy", "y") },
	func(c *Config) {
		c.rebind("*", "describe", "d", "enter")
		c.rebind("pods", "logs", "l enter", "l")
		c.rebind("secrets", "open", "enter", "x") // before shell takes s
		c.rebind("pods", "shell", "h", "s")
		c.rebind("pods", "forward", "w", "f")
	},
	func(c *Config) { c.rename("secrets", "open", "extract") },
	func(c *Config) {
		c.offerCommand("*", "delete", "ctrl+d")
		c.dropCommand("pods", "delete") // now general, on the "*" binding
	},
}

// dropCommand removes a section's command, if the file has it (used when a
// command becomes general and its old per-section binding is no longer used).
func (c *Config) dropCommand(section, command string) {
	if cmds := c.Commands[section]; cmds != nil {
		delete(cmds, command)
	}
}

// rename gives a section's command its new name, on the same keys.
func (c *Config) rename(section, from, to string) {
	cmds := c.Commands[section]
	keys, ok := cmds[from]
	if !ok {
		return
	}
	delete(cmds, from)
	if _, set := cmds[to]; !set {
		cmds[to] = keys
	}
}

//go:embed default.yaml
var defaultYAML []byte

type Config struct {
	Version  int      `yaml:"version"`
	Sections Sections `yaml:"sections"`
	// ResourceOrder is the order of the sections, top to bottom; sections
	// not listed follow in their built-in order.
	ResourceOrder []string `yaml:"resource_order"`
	// Hide lists, per kind, the row states not shown, e.g. pods: [completed].
	Hide map[string][]string `yaml:"hide"`
	// Commands are, per section ("*" for every section), the commands the
	// selected row offers and their keys, e.g. pods: {shell: h, logs: l enter}.
	Commands map[string]map[string]string `yaml:"commands"`
	// Status lists, per section ("*" for every section), what it shows in
	// the status line, e.g. pods: [lights, forwards].
	Status map[string][]string `yaml:"status"`
	// Layout remembers where the divider sits between sections and change log.
	Layout Layout `yaml:"layout"`
	// Rail sets the time line along the left edge and the divider.
	Rail Rail `yaml:"rail"`
	// Namespaces is the last namespace per context, used when -n is not given.
	Namespaces map[string]string `yaml:"namespaces,omitempty"`
	// Colors are a version 2 file's colors, moved to theme.yaml on load.
	Colors *legacyColors `yaml:"colors,omitempty"`
	// Theme is theme.yaml, next to the file; ThemeErr says why it is the
	// default instead.
	Theme    Theme `yaml:"-"`
	ThemeErr error `yaml:"-"`
	// FrameStyle is frame_style.yaml, next to the file; FrameStyleErr says
	// why it is the default instead.
	FrameStyle    FrameStyle `yaml:"-"`
	FrameStyleErr error      `yaml:"-"`

	path     string
	readOnly bool // written by a newer kfs: never overwrite it
}

type Sections struct {
	Hidden []string `yaml:"hidden"`
}

// Layout remembers where the divider between the sections and the change log
// sits, as the change log's share of the space (5–95, percent).
type Layout struct {
	ChangesPct int `yaml:"changes_pct"`
}

// Rail is the time line from the kfs badge down the left edge and along the
// divider: it shows the last Minutes, newest at the top.
type Rail struct {
	Minutes int `yaml:"minutes"`
}

// RailWindow is how much time the rail shows (10 minutes if not set).
func (c *Config) RailWindow() time.Duration {
	if c == nil || c.Rail.Minutes <= 0 {
		return 10 * time.Minute
	}
	return time.Duration(c.Rail.Minutes) * time.Minute
}

// Default returns the built-in config (default.yaml, theme.yaml,
// frame_style.yaml); it is
// not saved.
func Default() *Config {
	c := &Config{}
	if err := yaml.Unmarshal(defaultYAML, c); err != nil {
		panic("config: default.yaml: " + err.Error())
	}
	c.Theme = DefaultTheme()
	c.FrameStyle = DefaultFrameStyle()
	return c
}

// Path is where the config lives: $XDG_CONFIG_HOME/kfs/config.yaml, by
// default ~/.config/kfs/config.yaml.
func Path() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "kfs", "config.yaml")
}

// Load reads the config at path and the theme and frame style next to it. A missing file
// starts as default.yaml / theme.yaml (and is written, comments and all);
// keys missing from a file take their defaults. A broken theme leaves the
// default colors (and ThemeErr).
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if err := write(path, defaultYAML); err != nil {
			return nil, err
		}
		data, err = defaultYAML, nil
	}
	if err != nil {
		return nil, err
	}
	c := &Config{path: path}
	if err := yaml.Unmarshal(data, c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	upgraded := c.preflight()
	c.fill(Default())
	c.Theme, c.ThemeErr = LoadTheme(ThemePath(path), c.Colors)
	c.FrameStyle, c.FrameStyleErr = LoadFrameStyle(FrameStylePath(path))
	if c.Colors != nil && c.ThemeErr == nil && !c.readOnly {
		c.Colors, upgraded = nil, true
	}
	if upgraded {
		_ = c.Save() // kfs runs on the upgraded config even if it cannot write it
	}
	return c, nil
}

// preflight brings an older file to Version, upgrade by upgrade, and
// reports whether it did. A file without a version is version 1. A newer
// one is read as far as this kfs understands it and never written back, so
// its settings survive.
func (c *Config) preflight() (upgraded bool) {
	if c.Version == 0 {
		c.Version = 1
	}
	if c.Version > Version {
		c.readOnly = true
		return false
	}
	for ; c.Version < Version; c.Version++ {
		upgrades[c.Version-1](c)
		upgraded = true
	}
	return upgraded
}

// offerCommand binds a section's command to key in a file whose section
// says nothing about it, unless another of its commands has that key. A
// file without the section gets the whole default section from fill.
func (c *Config) offerCommand(section, command, key string) {
	cmds := c.Commands[section]
	if cmds == nil {
		return
	}
	if _, set := cmds[command]; set {
		return
	}
	for _, keys := range cmds {
		if slices.Contains(strings.Fields(keys), key) {
			return
		}
	}
	cmds[command] = key
}

// rebind moves a section's command from key from to key to, if the file
// still has it on from (the old default) and no other command of the
// section has to.
func (c *Config) rebind(section, command, from, to string) {
	cmds := c.Commands[section]
	if cmds == nil || cmds[command] != from {
		return
	}
	for name, keys := range cmds {
		if name != command && slices.ContainsFunc(strings.Fields(to), func(k string) bool { return slices.Contains(strings.Fields(keys), k) }) {
			return
		}
	}
	cmds[command] = to
}

// fill gives keys the file does not have their defaults. A section missing
// from commands gets its default commands (so a new section brings its
// own); "pods: {}" means none.
func (c *Config) fill(d *Config) {
	if c.Hide == nil {
		c.Hide = d.Hide
	}
	if c.ResourceOrder == nil {
		c.ResourceOrder = d.ResourceOrder
	}
	if c.Commands == nil {
		c.Commands = map[string]map[string]string{}
	}
	for section, cmds := range d.Commands {
		if _, ok := c.Commands[section]; !ok {
			c.Commands[section] = cmds
		}
	}
	if c.Status == nil {
		c.Status = map[string][]string{}
	}
	for section, items := range d.Status {
		if _, ok := c.Status[section]; !ok {
			c.Status[section] = items
		}
	}
	if c.Layout.ChangesPct == 0 {
		c.Layout.ChangesPct = d.Layout.ChangesPct
	}
	if c.Rail.Minutes == 0 {
		c.Rail.Minutes = d.Rail.Minutes
	}
}

// ReadOnly reports whether the file came from a newer kfs.
func (c *Config) ReadOnly() bool { return c != nil && c.readOnly }

// Save writes the config (atomically: a crash leaves the old file).
func (c *Config) Save() error {
	if c == nil || c.readOnly || c.path == "" {
		return nil
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(c); err != nil {
		return err
	}
	return write(c.path, b.Bytes())
}

func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Hidden reports whether a section is hidden.
func (c *Config) Hidden(section string) bool {
	return c != nil && slices.Contains(c.Sections.Hidden, section)
}

// SetHidden shows or hides a section.
func (c *Config) SetHidden(section string, hidden bool) {
	c.Sections.Hidden = toggle(c.Sections.Hidden, section, hidden)
}

// StateHidden reports whether rows of a kind in a state are hidden.
func (c *Config) StateHidden(kind, state string) bool {
	return c != nil && state != "" && slices.Contains(c.Hide[kind], state)
}

// SetStateHidden shows or hides the rows of a kind in a state.
func (c *Config) SetStateHidden(kind, state string, hidden bool) {
	if c.Hide == nil {
		c.Hide = map[string][]string{}
	}
	c.Hide[kind] = toggle(c.Hide[kind], state, hidden)
}

// CommandKeys returns the keys a section's command is bound to (none: not
// offered); "*" applies to every section unless the section names the
// command itself.
func (c *Config) CommandKeys(section, command string) []string {
	if c == nil {
		return nil
	}
	keys, ok := c.Commands[section][command]
	if !ok {
		keys = c.Commands["*"][command]
	}
	return strings.Fields(keys)
}

// StatusItems lists what a section shows in the status line: its own items,
// then those for every section ("*").
func (c *Config) StatusItems(section string) []string {
	if c == nil {
		return nil
	}
	out := slices.Clone(c.Status[section])
	for _, it := range c.Status["*"] {
		if !slices.Contains(out, it) {
			out = append(out, it)
		}
	}
	return out
}

// Order sorts names (sections in their built-in order) by ResourceOrder;
// names it does not list keep their built-in order, after those it does.
func (c *Config) Order(names []string) []string {
	out := make([]string, 0, len(names))
	if c != nil {
		for _, n := range c.ResourceOrder {
			if slices.Contains(names, n) && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	for _, n := range names {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// SetNamespace remembers the namespace last used in a context.
func (c *Config) SetNamespace(context, ns string) {
	if c.Namespaces == nil {
		c.Namespaces = map[string]string{}
	}
	c.Namespaces[context] = ns
}

// ChangesPct is the change log's share of the space (5–95, percent); 0 when
// unset, in which case the caller falls back to its default.
func (c *Config) ChangesPct() int {
	if c == nil || c.Layout.ChangesPct <= 0 {
		return 0
	}
	return max(5, min(95, c.Layout.ChangesPct))
}

// SetChangesPct stores the change log's share of the space (clamped 5–95).
func (c *Config) SetChangesPct(pct int) {
	c.Layout.ChangesPct = max(5, min(95, pct))
}

// toggle removes s from list, and adds it back when on; never nil.
func toggle(list []string, s string, on bool) []string {
	out := []string{}
	for _, it := range list {
		if it != s {
			out = append(out, it)
		}
	}
	if on {
		out = append(out, s)
	}
	return out
}
