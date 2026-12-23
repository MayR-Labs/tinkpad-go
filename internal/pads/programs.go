package pads

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/MayR-Labs/tinkpad-go/internal/lang"
)

// Program says which program runs a pad, or how to get it
type Program struct {
	Lang    string `json:"lang"`
	Name    string `json:"name"`
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
	// Chosen says where somebody picked it: pad, project or settings
	Chosen string `json:"chosen,omitempty"`
	Note   string `json:"note,omitempty"` // the project asks for another version
	// Wanted is an installed one that the project asks for
	Wanted  *lang.Program `json:"wanted,omitempty"`
	Missing bool          `json:"missing,omitempty"`
	Problem string        `json:"problem,omitempty"`
	Hints   []lang.Hint   `json:"hints,omitempty"`
	URL     string        `json:"url,omitempty"`
	OS      string        `json:"os"`
}

// choice is a program somebody picked, and where
type choice struct{ path, where string }

var places = map[string]string{"pad": "for this pad", "project": "for this project", "settings": "in Settings"}

// choice is the nearest one: the pad's, its project's, or the one in the
// settings. The caller holds the lock.
func (p *Pads) choice(pad *Pad, l string) choice {
	if pad.Program != "" {
		return choice{pad.Program, "pad"}
	}
	if proj := p.project(pad.Project); proj != nil && proj.Programs[l] != "" {
		return choice{proj.Programs[l], "project"}
	}
	return p.usual(l)
}

func (p *Pads) usual(l string) choice {
	if path := p.data.Settings.Programs[l]; path != "" {
		return choice{path, "settings"}
	}
	return choice{}
}

func (p *Pads) find(l *lang.Lang, environ []string, root string, c choice) (lang.Program, Program) {
	got, err := l.Find(environ, root, c.path)
	out := Program{Lang: l.ID, Name: l.Name, Path: got.Path, Version: got.Version, Chosen: c.where, OS: runtime.GOOS}
	if err != nil {
		out.Problem, out.Missing, out.Path = err.Error(), errors.Is(err, lang.ErrMissing), ""
		if c.path != "" {
			out.Problem = fmt.Sprintf("the %s chosen %s doesn't work: %s", l.Name, places[c.where], err)
		}
		out.Hints, out.URL = l.Hints(environ), l.URL
	} else {
		out.Note = l.Asks(root, got)
	}
	return got, out
}

// needs is what it takes to look for a pad's program
type needs struct {
	lang    *lang.Lang
	environ []string
	root    string
	choice  choice
}

func (p *Pads) needs(id string) (needs, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	pad := p.pad(id)
	if pad == nil {
		return needs{}, ErrNotFound
	}
	k, _ := lang.KindOf(pad.Kind)
	l := lang.Of(k.Lang)
	if l == nil && k.ID != "" {
		return needs{}, fmt.Errorf("a %s pad needs no program", k.Name)
	}
	if l == nil {
		return needs{}, errors.New("choose a language first")
	}
	environ, root, err := p.environ(pad)
	return needs{l, environ, root, p.choice(pad, l.ID)}, err
}

// ProgramOf looks for the program a pad needs
func (p *Pads) ProgramOf(id string) (Program, error) {
	n, err := p.needs(id)
	if err != nil {
		return Program{}, err
	}
	_, out := p.find(n.lang, n.environ, n.root, n.choice)
	if out.Note != "" {
		for _, x := range n.lang.All(n.environ, n.root) {
			if x.Fits {
				out.Wanted = &x.Program
				break
			}
		}
	}
	return out, nil
}

// Versions are the programs a pad could run with
type Versions struct {
	Name     string           `json:"name"`
	Programs []lang.Installed `json:"programs"`
	Auto     *lang.Program    `json:"auto,omitempty"` // the one that runs when nobody chose
	Pad      string           `json:"pad,omitempty"`  // what was chosen for it
	Project  string           `json:"project,omitempty"`
	Settings string           `json:"settings,omitempty"`
}

// VersionsFor lists the installed versions a pad can choose from
func (p *Pads) VersionsFor(id string) (Versions, error) {
	n, err := p.needs(id)
	if err != nil {
		return Versions{}, err
	}
	out := Versions{Name: n.lang.Name, Programs: n.lang.All(n.environ, n.root)}
	if got, err := n.lang.Find(n.environ, n.root, ""); err == nil {
		out.Auto = &got
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	pad := p.pad(id)
	if pad == nil {
		return Versions{}, ErrNotFound
	}
	out.Pad, out.Settings = pad.Program, p.data.Settings.Programs[n.lang.ID]
	if proj := p.project(pad.Project); proj != nil {
		out.Project = proj.Programs[n.lang.ID]
	}
	return out, nil
}

// Choose picks a pad's program: for the pad alone, its project, or every pad
// ("settings"). An empty path takes the choice back. The nearer choices of
// this pad make way, or it wouldn't follow.
func (p *Pads) Choose(id, where, path string) error {
	n, err := p.needs(id)
	if err != nil {
		return err
	}
	path = strings.TrimSpace(path)
	if path != "" {
		if !filepath.IsAbs(path) {
			return fmt.Errorf("write the whole path of the %s program", n.lang.Name)
		}
		if _, err := n.lang.Check(n.environ, path); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	pad := p.pad(id)
	if pad == nil {
		return ErrNotFound
	}
	proj := p.project(pad.Project)
	set := func(m map[string]string, path string) map[string]string {
		m = maps.Clone(m)
		if m == nil {
			m = map[string]string{}
		}
		if m[n.lang.ID] = path; path == "" {
			delete(m, n.lang.ID)
		}
		return m
	}
	switch where {
	case "pad":
		pad.Program = path
	case "project":
		if proj == nil {
			return errors.New("this pad has no project")
		}
		pad.Program, proj.Programs = "", set(proj.Programs, path)
	case "settings":
		pad.Program = ""
		if proj != nil {
			proj.Programs = set(proj.Programs, "")
		}
		p.data.Settings.Programs = set(p.data.Settings.Programs, path)
		p.tell(message{"t": "settings", "settings": p.data.Settings})
	default:
		return fmt.Errorf("a version can't be chosen for %q", where)
	}
	p.changed()
	return nil
}

// Programs looks for every language, for pads without a project
func (p *Pads) Programs() []Program {
	p.mu.Lock()
	environ := p.data.Env
	chosen := make([]choice, len(lang.Langs))
	for i := range lang.Langs {
		chosen[i] = p.usual(lang.Langs[i].ID)
	}
	p.mu.Unlock()
	out := make([]Program, len(lang.Langs))
	var wg sync.WaitGroup
	for i := range lang.Langs {
		wg.Go(func() { _, out[i] = p.find(&lang.Langs[i], environ, "", chosen[i]) })
	}
	wg.Wait()
	return out
}
