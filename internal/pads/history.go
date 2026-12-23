package pads

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MayR-Labs/tinkpad-go/internal/runner"
	"github.com/MayR-Labs/tinkpad-go/internal/state"
)

const (
	maxHistory = 200
	maxEntry   = 256 << 10
	maxKept    = 256 << 10 // of one run's output
	outputDir  = "output"
)

// Entry is a run in the history. What it gave is in a file of its own, so
// that saving the history doesn't write all of it each time.
type Entry struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Project     string    `json:"project,omitempty"`
	ProjectName string    `json:"projectName,omitempty"`
	Version     string    `json:"version,omitempty"`
	Code        string    `json:"code"`
	At          time.Time `json:"at"`
	Millis      int64     `json:"ms"`
	Reason      string    `json:"reason"`
	Output      bool      `json:"output,omitempty"` // it was kept
	Sum         string    `json:"sum,omitempty"`    // tells one output from another
}

// Kept is the output of an earlier run
type Kept struct {
	Events []runner.Event `json:"events"`
	Cut    bool           `json:"cut,omitempty"` // there was more
}

// record keeps a run. The same code with the same output takes the place of
// the entry before; another output is worth comparing, and stays beside it.
func (p *Pads) record(e *Entry, events []runner.Event) {
	if strings.TrimSpace(e.Code) == "" || len(e.Code) > maxEntry {
		return
	}
	if proj := p.project(e.Project); proj != nil {
		e.ProjectName = proj.Name
	}
	if p.data.Settings.KeepOutput {
		e.Sum = sum(events)
		if err := state.Save(filepath.Join(p.dir, outputDir), e.ID+".json", cut(events)); err != nil {
			log.Printf("can't keep the output of a run: %v", err)
		} else {
			e.Output = true
		}
	}
	p.unlist(func(x *Entry) bool {
		return x.Code == e.Code && x.Kind == e.Kind && x.Project == e.Project && (x.Sum == e.Sum || x.Sum == "" || e.Sum == "")
	})
	p.history = append(p.history, e)
	for len(p.history) > maxHistory {
		p.dropOutput(p.history[0])
		p.history = slices.Delete(p.history, 0, 1)
	}
	p.later(historyFile)
}

// unlist deletes the entries that fit, and what they gave
func (p *Pads) unlist(fits func(*Entry) bool) {
	p.history = slices.DeleteFunc(p.history, func(x *Entry) bool {
		if !fits(x) {
			return false
		}
		p.dropOutput(x)
		return true
	})
}

func (p *Pads) dropOutput(e *Entry) {
	if e.Output {
		_ = os.Remove(filepath.Join(p.dir, outputDir, e.ID+".json"))
	}
	e.Output, e.Sum = false, ""
}

// sum is the same for runs that gave the same. How long a query took is left
// out, as it never is.
func sum(events []runner.Event) string {
	h := sha256.New()
	for _, e := range events {
		if e.T != "end" && e.T != "query" {
			fmt.Fprintf(h, "%s %s %q %s\n", e.T, e.Stream, e.Text, e.Data)
		}
	}
	return hex.EncodeToString(h.Sum(nil)[:12])
}

// cut keeps the beginning of what a run gave, and how it ended
func cut(events []runner.Event) Kept {
	k := Kept{Events: []runner.Event{}}
	room := maxKept
	for _, e := range events {
		size := len(e.Text) + len(e.Data)
		switch {
		case e.T == "end" || (size <= room && !k.Cut):
			k.Events = append(k.Events, e)
			room -= size
		case e.T == "out" && !k.Cut:
			n := room
			for n > 0 && !utf8.RuneStart(e.Text[n]) {
				n--
			}
			e.Text = e.Text[:n]
			k.Events, k.Cut = append(k.Events, e), true
		default:
			k.Cut = true
		}
	}
	return k
}

// tidy deletes outputs that belong to no entry, which a crash can leave
func (p *Pads) tidy() {
	dir := filepath.Join(p.dir, outputDir)
	have := map[string]bool{}
	for _, e := range p.history {
		have[e.ID+".json"] = e.Output
	}
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if !have[f.Name()] && strings.HasSuffix(f.Name(), ".json") {
			_ = os.Remove(filepath.Join(dir, f.Name()))
		}
	}
}

// History lists the runs, the latest first
func (p *Pads) History() []Entry {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := []Entry{}
	for _, e := range slices.Backward(p.history) {
		out = append(out, *e)
	}
	return out
}

// OutputOf is what an earlier run gave
func (p *Pads) OutputOf(id string) (Kept, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := slices.IndexFunc(p.history, func(x *Entry) bool { return x.ID == id && x.Output })
	if i < 0 {
		return Kept{}, ErrNotFound
	}
	var k Kept
	b, err := os.ReadFile(filepath.Join(p.dir, outputDir, id+".json"))
	if err != nil {
		return k, fmt.Errorf("that output: %w", ErrNotFound)
	}
	return k, json.Unmarshal(b, &k)
}

// Unrecord deletes one entry, or all of them when id is empty
func (p *Pads) Unrecord(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := len(p.history)
	p.unlist(func(x *Entry) bool { return id == "" || x.ID == id })
	if id != "" && len(p.history) == n {
		return fmt.Errorf("that entry: %w", ErrNotFound)
	}
	p.later(historyFile)
	return nil
}
