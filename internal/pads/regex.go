package pads

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/MayR-Labs/tinkpad-go/internal/lang"
	"github.com/MayR-Labs/tinkpad-go/internal/runner"
)

// RegexTried is a pattern's result, with the version that gave it
type RegexTried struct {
	runner.RegexResult
	Version string `json:"version,omitempty"`
}

// Regex tries a pattern with the PHP or Python that pads without a project
// use, or as Go does
func (p *Pads) Regex(ctx context.Context, r runner.Regex) (RegexTried, error) {
	var program lang.Program
	p.mu.Lock()
	environ, chosen := p.data.Env, p.usual(r.Flavour)
	p.mu.Unlock()
	if l := lang.Of(r.Flavour); l != nil && r.Flavour != "go" {
		var about Program
		if program, about = p.find(l, environ, "", chosen); about.Problem != "" {
			return RegexTried{}, errors.New(about.Problem)
		}
	}
	got, err := r.Try(ctx, program, environ)
	return RegexTried{got, program.Version}, err
}

// start is how a closed pad begins, to tell it from the others
func start(x *Pad) string {
	code := x.Code
	if x.Kind == "regex" {
		var r struct{ Pattern, Text string }
		_ = json.Unmarshal([]byte(code), &r)
		if code = r.Pattern; code == "" {
			code = r.Text
		}
	}
	return firstRunes(strings.TrimSpace(code), 80)
}
