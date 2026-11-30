package config

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// FrameStyle is the characters the frames are drawn with, frame_style.yaml
// next to the config. The defaults are frame_style.yaml, compiled in. The
// corners, rules and sides are one cell each; the ends round the names may be
// any text, also empty: a file that sets one to "" keeps it empty.
type FrameStyle struct {
	CornerTopLeft       string `yaml:"frame-corner-top-left"`
	CornerTopRight      string `yaml:"frame-corner-top-right"`
	CornerBottomLeft    string `yaml:"frame-corner-bottom-left"`
	CornerBottomRight   string `yaml:"frame-corner-bottom-right"`
	Top                 string `yaml:"frame-top"`
	Bottom              string `yaml:"frame-bottom"`
	Left                string `yaml:"frame-left"`
	Right               string `yaml:"frame-right"`
	HeaderLeft          string `yaml:"frame-header-left"`
	HeaderRight         string `yaml:"frame-header-right"`
	HeaderResourceLeft  string `yaml:"frame-header-resource-left"`
	HeaderResourceRight string `yaml:"frame-header-resource-right"`
}

//go:embed frame_style.yaml
var defaultFrameStyleYAML []byte

// DefaultFrameStyle returns the built-in frame style (frame_style.yaml).
func DefaultFrameStyle() FrameStyle {
	var s FrameStyle
	if err := yaml.Unmarshal(defaultFrameStyleYAML, &s); err != nil {
		panic("config: frame_style.yaml: " + err.Error())
	}
	return s
}

// FrameStylePath is the frame style next to the config at configPath.
func FrameStylePath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "frame_style.yaml")
}

// LoadFrameStyle reads the frame style at path; keys it does not set take
// their defaults and are added to the file. A missing file is written: the
// defaults, comments and all.
func LoadFrameStyle(path string) (FrameStyle, error) {
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		data = defaultFrameStyleYAML
		if err := write(path, data); err != nil {
			return DefaultFrameStyle(), err
		}
	case err != nil:
		return DefaultFrameStyle(), err
	}
	s := DefaultFrameStyle() // the file overrides only what it sets, "" included
	if err := yaml.Unmarshal(data, &s); err != nil {
		return DefaultFrameStyle(), fmt.Errorf("%s: %w", path, err)
	}
	if missing := missingFrameKeys(data); len(missing) > 0 {
		add := "\n# Added by kfs: keys this file did not have yet.\n" + strings.Join(missing, "\n") + "\n"
		if !bytes.HasSuffix(data, []byte("\n")) {
			add = "\n" + add
		}
		_ = write(path, append(data, add...)) // the defaults apply even if the file cannot be written
	}
	return s, nil
}

// missingFrameKeys are the lines (key: value) of the built-in frame style's
// keys that data does not set, in the built-in order.
func missingFrameKeys(data []byte) []string {
	var have map[string]any
	_ = yaml.Unmarshal(data, &have)
	doc := &yaml.Node{}
	if err := yaml.Unmarshal(defaultFrameStyleYAML, doc); err != nil {
		panic("config: frame_style.yaml: " + err.Error())
	}
	m := doc.Content[0]
	var out []string
	for i := 0; i+1 < len(m.Content); i += 2 {
		if _, ok := have[m.Content[i].Value]; !ok {
			out = append(out, fmt.Sprintf("%s: %q", m.Content[i].Value, m.Content[i+1].Value))
		}
	}
	return out
}
