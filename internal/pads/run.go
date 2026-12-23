package pads

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/MayR-Labs/tinkpad-go/internal/detect"
	"github.com/MayR-Labs/tinkpad-go/internal/lang"
	"github.com/MayR-Labs/tinkpad-go/internal/runner"
)

// activity is a pad's latest run
type activity struct {
	id     int
	run    *runner.Run // nil once it ended
	began  time.Time
	events []runner.Event
}

func (a *activity) view() map[string]any {
	return map[string]any{"id": a.id, "running": a.run != nil, "began": a.began, "events": slices.Clone(a.events)}
}

// LiveError means the code would run against something live, and that the
// person hasn't agreed to it. Its text says why.
type LiveError struct{ detect.Live }

func (e LiveError) Error() string { return e.Why }

// Run starts a pad with this code. agreed is the reason not to, if the person
// was shown one and wants to go on. It has to be the one that holds now.
func (p *Pads) Run(id, code, agreed string) error {
	if len(code) > maxCode {
		return errors.New("that is too long for a pad")
	}
	p.mu.Lock()
	pad := p.pad(id)
	if pad == nil {
		p.mu.Unlock()
		return ErrNotFound
	}
	kind, ok := lang.KindOf(pad.Kind)
	if !ok {
		p.mu.Unlock()
		return errors.New("choose a language first")
	}
	environ, root, err := p.environ(pad)
	if proj := p.project(pad.Project); proj != nil && err == nil {
		before := proj.live
		if p.look(proj); !reflect.DeepEqual(before, proj.live) {
			p.changed()
		}
		if proj.live != nil && proj.live.Why != agreed {
			err = LiveError{*proj.live}
		}
	}
	settings, project, chosen := p.data.Settings, pad.Project, p.choice(pad, kind.Lang)
	p.mu.Unlock()
	if err != nil {
		return err
	}
	program, about := p.find(lang.Of(kind.Lang), environ, root, chosen)
	if about.Problem != "" {
		return errors.New(about.Problem)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return errors.New("Tinkpad is stopping")
	}
	if p.pad(id) != pad {
		return ErrNotFound
	}
	if a := p.runs[id]; a != nil && a.run != nil {
		return ErrBusy
	}
	p.lastRun++
	a := &activity{id: p.lastRun, began: time.Now()}
	spec := runner.Spec{Kind: kind, Code: code, Program: program, Root: root, Dir: p.scratch, Env: environ, Timeout: time.Duration(settings.Timeout) * time.Second}
	// The first event needs the lock this holds, so none can come before a.run is set
	run, err := runner.Start(spec, func(e runner.Event) { p.happened(id, a, e, kind.ID, project, code) })
	if err != nil {
		return err
	}
	a.run = run
	p.runs[id] = a
	pad.Used = time.Now()
	p.tell(message{"t": "began", "pad": id, "run": a.id, "at": a.began})
	return nil
}

func (p *Pads) happened(id string, a *activity, e runner.Event, kind, project, code string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if n := len(a.events); n > 0 && e.T == "out" && a.events[n-1].T == "out" && a.events[n-1].Stream == e.Stream && len(a.events[n-1].Text) < 64<<10 {
		a.events[n-1].Text += e.Text
	} else {
		a.events = append(a.events, e)
	}
	if e.T == "end" {
		a.run = nil
		p.record(&Entry{ID: newID(), Kind: kind, Project: project, Code: code, At: a.began, Millis: e.Millis, Reason: e.Reason})
	}
	if p.runs[id] == a { // not closed since
		p.tell(message{"t": "event", "pad": id, "run": a.id, "event": e})
	}
}

// Stop ends a pad's run
func (p *Pads) Stop(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.runs[id]
	if a == nil || a.run == nil {
		return nil // it ended by itself just now
	}
	a.run.Stop()
	return nil
}

// Clear forgets what a pad's last run gave
func (p *Pads) Clear(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if a := p.runs[id]; a != nil {
		if a.run != nil {
			return ErrBusy
		}
		delete(p.runs, id)
		p.tell(message{"t": "cleared", "pad": id})
	}
	return nil
}

// ---------- history ----------

const (
	maxHistory = 200
	maxEntry   = 256 << 10
)

// Entry is a run in the history
type Entry struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Project     string    `json:"project,omitempty"`
	ProjectName string    `json:"projectName,omitempty"`
	Code        string    `json:"code"`
	At          time.Time `json:"at"`
	Millis      int64     `json:"ms"`
	Reason      string    `json:"reason"`
}

// record keeps a run. The same code again takes the place of the last entry.
func (p *Pads) record(e *Entry) {
	if strings.TrimSpace(e.Code) == "" || len(e.Code) > maxEntry {
		return
	}
	if proj := p.project(e.Project); proj != nil {
		e.ProjectName = proj.Name
	}
	p.history = slices.DeleteFunc(p.history, func(x *Entry) bool { return x.Code == e.Code && x.Kind == e.Kind && x.Project == e.Project })
	p.history = append(p.history, e)
	if n := len(p.history); n > maxHistory {
		p.history = slices.Delete(p.history, 0, n-maxHistory)
	}
	p.later(historyFile)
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

// Unrecord deletes one entry, or all of them when id is empty
func (p *Pads) Unrecord(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := len(p.history)
	p.history = slices.DeleteFunc(p.history, func(x *Entry) bool { return id == "" || x.ID == id })
	if id != "" && len(p.history) == n {
		return fmt.Errorf("that entry: %w", ErrNotFound)
	}
	p.later(historyFile)
	return nil
}
