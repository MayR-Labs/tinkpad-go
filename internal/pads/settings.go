package pads

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MayR-Labs/tinkpad-go/internal/lang"
)

// Settings are the person's own
type Settings struct {
	Theme    string            `json:"theme"`   // system, light or dark
	Accent   string            `json:"accent"`  // a name the UI knows
	Font     int               `json:"font"`    // pixels, in the editor and output
	Layout   string            `json:"layout"`  // auto, side or below
	Wrap     bool              `json:"wrap"`    // wrap long lines
	Timeout  int               `json:"timeout"` // seconds a run may take; 0 for no limit
	Port     int               `json:"port"`    // 0 for the usual one
	Programs map[string]string `json:"programs"`
	// KeepOutput keeps what the runs in the history gave
	KeepOutput bool `json:"keepOutput"`
}

func defaults() Settings {
	return Settings{Theme: "system", Accent: "violet", Font: 14, Layout: "auto", Wrap: true, Timeout: 60, Programs: map[string]string{}, KeepOutput: true}
}

// fix puts values that make no sense back to the usual ones
func (s *Settings) fix() {
	d := defaults()
	if !slices.Contains([]string{"system", "light", "dark"}, s.Theme) {
		s.Theme = d.Theme
	}
	if !slices.Contains([]string{"auto", "side", "below"}, s.Layout) {
		s.Layout = d.Layout
	}
	if s.Accent == "" || strings.Trim(s.Accent, "abcdefghijklmnopqrstuvwxyz") != "" {
		s.Accent = d.Accent
	}
	if s.Font < 10 || s.Font > 28 {
		s.Font = d.Font
	}
	if s.Timeout < 0 || s.Timeout > 24*3600 {
		s.Timeout = d.Timeout
	}
	if s.Port < 0 || s.Port > 65535 {
		s.Port = 0
	}
	if s.Programs == nil {
		s.Programs = map[string]string{}
	}
}

// Settings are the current ones
func (p *Pads) Settings() Settings {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.data.Settings
}

// Set changes the settings named in a JSON object
func (p *Pads) Set(change json.RawMessage) (Settings, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.data.Settings
	s.Programs = nil // a map given replaces the old one instead of joining it
	dec := json.NewDecoder(bytes.NewReader(change))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return s, fmt.Errorf("these settings can't be read: %w", err)
	}
	if s.Programs == nil {
		s.Programs = p.data.Settings.Programs
	}
	s.Programs = maps.Clone(s.Programs)
	for id, path := range s.Programs {
		path = strings.TrimSpace(path)
		s.Programs[id] = path
		switch {
		case lang.Of(id) == nil:
			return s, fmt.Errorf("Tinkpad doesn't know the language %q", id)
		case path == "":
			delete(s.Programs, id)
		case !filepath.IsAbs(path):
			return s, fmt.Errorf("write the whole path of the %s program", lang.Of(id).Name)
		}
	}
	s.fix()
	if p.data.Settings.KeepOutput && !s.KeepOutput {
		for _, e := range p.history {
			p.dropOutput(e)
		}
		p.later(historyFile)
	}
	p.data.Settings = s
	p.later(padsFile)
	p.tell(message{"t": "settings", "settings": s})
	return s, nil
}
