package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MayR-Labs/tinkpad-go/internal/env"
	"github.com/MayR-Labs/tinkpad-go/internal/lang"
)

// Regex is a pattern to try on a text. JavaScript isn't among the flavours:
// the page has it.
type Regex struct {
	Flavour string  `json:"flavour"` // php, python or go
	Pattern string  `json:"pattern"`
	Flags   string  `json:"flags"`
	Text    string  `json:"text"`
	Replace *string `json:"replace"`
}

// RegexResult is what it found
type RegexResult struct {
	// Matches has the groups of each one, the whole match first. They count as
	// JavaScript counts, in UTF-16.
	Matches  [][]RegexGroup `json:"matches"`
	More     bool           `json:"more,omitempty"` // than the ones given
	Replaced *string        `json:"replaced,omitempty"`
	Error    string         `json:"error,omitempty"` // what is wrong with the pattern
	Millis   float64        `json:"ms"`
}

// RegexGroup is a part of a match. From is -1 for one that isn't in it.
type RegexGroup struct {
	Name string `json:"name,omitempty"`
	From int    `json:"from"`
	To   int    `json:"to"`
}

// RegexFlags are the ones each flavour knows
var RegexFlags = map[string]string{"php": "imsxuUADJ", "python": "imsxa", "go": "imsU"}

const (
	maxMatches = 1000
	maxText    = 1 << 20
	regexTime  = 3 * time.Second
)

// Try runs a pattern. program is the flavour's own, except for Go, which
// Tinkpad is made of.
func (r Regex) Try(ctx context.Context, program lang.Program, environ []string) (RegexResult, error) {
	known, ok := RegexFlags[r.Flavour]
	if !ok {
		return RegexResult{}, fmt.Errorf("Tinkpad can't try patterns the way of %q", r.Flavour)
	}
	if strings.Trim(r.Flags, known) != "" {
		return RegexResult{}, fmt.Errorf("these flags aren't known there: %s", strings.Trim(r.Flags, known))
	}
	if len(r.Text) > maxText || len(r.Pattern) > maxText {
		return RegexResult{}, errors.New("that is too long to try")
	}
	var out RegexResult
	var err error
	if r.Flavour == "go" {
		out = r.inGo()
	} else {
		out, err = r.outside(ctx, program, environ)
	}
	if out.Matches == nil {
		out.Matches = [][]RegexGroup{}
	}
	toUTF16(r.Text, out.Matches)
	return out, err
}

func (r Regex) inGo() (out RegexResult) {
	pattern := r.Pattern
	if r.Flags != "" {
		pattern = "(?" + r.Flags + ")" + pattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		out.Error = strings.TrimPrefix(err.Error(), "error parsing regexp: ")
		return out
	}
	began := time.Now()
	found := re.FindAllStringSubmatchIndex(r.Text, maxMatches+1)
	out.Millis = float64(time.Since(began).Microseconds()) / 1000
	if len(found) > maxMatches {
		found, out.More = found[:maxMatches], true
	}
	names := re.SubexpNames()
	for _, m := range found {
		groups := make([]RegexGroup, len(names))
		for i, name := range names {
			groups[i] = RegexGroup{name, m[2*i], m[2*i+1]}
		}
		out.Matches = append(out.Matches, groups)
	}
	if r.Replace != nil {
		s := re.ReplaceAllString(r.Text, *r.Replace)
		out.Replaced = &s
	}
	return out
}

// outside asks the language itself. Some patterns take longer than anybody
// would wait, so it doesn't get much time.
func (r Regex) outside(ctx context.Context, program lang.Program, environ []string) (out RegexResult, err error) {
	name := map[string]string{"php": "regex.php", "python": "regex.py"}[r.Flavour]
	script, err := scripts.ReadFile("scripts/" + name)
	if err != nil {
		return out, err
	}
	dir, err := os.MkdirTemp("", "tinkpad-")
	if err != nil {
		return out, err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, name), script, 0o600); err != nil {
		return out, err
	}
	in, _ := json.Marshal(r)
	var stdout, stderr bytes.Buffer
	c := exec.Command(program.Path, filepath.Join(dir, name))
	c.Dir, c.Env = dir, env.With(environ, "PYTHONIOENCODING", "utf-8")
	c.Stdin, c.Stdout, c.Stderr = bytes.NewReader(in), &stdout, &stderr
	c.WaitDelay = time.Second
	ctx, cancel := context.WithTimeout(ctx, regexTime)
	defer cancel()
	wait, err := follow(ctx, c)
	if err != nil {
		return out, err
	}
	err = wait()
	if ctx.Err() != nil {
		return out, fmt.Errorf("it took longer than %d seconds and was stopped", int(regexTime.Seconds()))
	}
	// Something else may have been printed before it, such as a startup warning
	at := bytes.LastIndex(stdout.Bytes(), []byte("\x1eTP"))
	if at < 0 || json.Unmarshal(stdout.Bytes()[at+3:], &out) != nil {
		why := strings.TrimSpace(stderr.String() + "\n" + stdout.String())
		if why == "" && err != nil {
			why = err.Error()
		}
		return RegexResult{}, fmt.Errorf("%s couldn't try the pattern: %.500s", program.Path, why)
	}
	return out, nil
}

// toUTF16 turns places counted in bytes into ones counted in UTF-16. One
// inside a character, which PHP finds without the u flag, moves to its start.
func toUTF16(text string, matches [][]RegexGroup) {
	if len(matches) == 0 {
		return
	}
	at := make([]int32, len(text)+1)
	n := int32(0)
	for i, r := range text {
		size := 1
		if r != utf8.RuneError {
			size = utf8.RuneLen(r)
		} else if strings.HasPrefix(text[i:], "\uFFFD") {
			size = 3
		}
		for j := range size {
			at[i+j] = n
		}
		if n++; r > 0xFFFF {
			n++
		}
	}
	at[len(text)] = n
	for _, groups := range matches {
		for i, g := range groups {
			if g.From >= 0 && g.From <= g.To && g.To <= len(text) {
				groups[i].From, groups[i].To = int(at[g.From]), int(at[g.To])
			} else {
				groups[i].From, groups[i].To = -1, -1
			}
		}
	}
}
