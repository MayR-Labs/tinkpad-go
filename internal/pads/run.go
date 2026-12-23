package pads

import (
	"errors"
	"reflect"
	"slices"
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
	if !ok || kind.Lang == "" {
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
	run, err := runner.Start(spec, func(e runner.Event) {
		p.happened(id, a, e, Entry{Kind: kind.ID, Project: project, Code: code, Version: program.Version})
	})
	if err != nil {
		return err
	}
	a.run = run
	p.runs[id] = a
	pad.Used = time.Now()
	p.tell(message{"t": "began", "pad": id, "run": a.id, "at": a.began})
	return nil
}

func (p *Pads) happened(id string, a *activity, e runner.Event, entry Entry) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if n := len(a.events); n > 0 && e.T == "out" && a.events[n-1].T == "out" && a.events[n-1].Stream == e.Stream && len(a.events[n-1].Text) < 64<<10 {
		a.events[n-1].Text += e.Text
	} else {
		a.events = append(a.events, e)
	}
	if e.T == "end" {
		a.run = nil
		entry.ID, entry.At, entry.Millis, entry.Reason = newID(), a.began, e.Millis, e.Reason
		p.record(&entry, a.events)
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
