// Package pads is everything the daemon knows: the open pads, the projects
// they belong to, what is running, the history and the settings. Pages follow
// it through a stream of messages.
package pads

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MayR-Labs/tinkpad-go/internal/detect"
	"github.com/MayR-Labs/tinkpad-go/internal/env"
	"github.com/MayR-Labs/tinkpad-go/internal/lang"
	"github.com/MayR-Labs/tinkpad-go/internal/state"
)

var (
	// ErrNotFound means the pad, project or entry is gone
	ErrNotFound = errors.New("it isn't there any more")
	// ErrBusy means the pad is running already
	ErrBusy = errors.New("this pad is already running")
)

const (
	padsFile    = "pads.json"
	historyFile = "history.json"
	maxCode     = 4 << 20
	maxClosed   = 20
	saveAfter   = 200 * time.Millisecond
)

// Pad is one tab
type Pad struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"` // empty until a language is chosen
	Project string    `json:"project,omitempty"`
	Title   string    `json:"title,omitempty"` // when the person gave it one
	Code    string    `json:"code"`
	Used    time.Time `json:"used"`
}

// Project is a folder that was opened
type Project struct {
	detect.Project
	Env    []string  `json:"env,omitempty"` // the harmless part, for after a restart
	Opened time.Time `json:"opened"`
}

type saved struct {
	Pads     []*Pad     `json:"pads"`
	Closed   []*Pad     `json:"closed,omitempty"` // the last one closed comes last
	Projects []*Project `json:"projects"`
	Settings Settings   `json:"settings"`
	Env      []string   `json:"-"` // for pads without a project
}

// Pads holds it all
type Pads struct {
	dir     string
	scratch string // where pads without a project run

	mu      sync.Mutex
	data    saved
	history []*Entry
	envs    map[string][]string // project -> the full environment of its shell, never saved
	runs    map[string]*activity
	lastRun int
	pages   map[*Page]bool
	timer   *time.Timer
	dirty   map[string]bool // files to save
	closed  bool
}

// Load reads what an earlier daemon saved in dir. environ is what the daemon
// itself was started with.
func Load(dir string, environ []string) (*Pads, error) {
	p := &Pads{dir: dir, scratch: filepath.Join(dir, "scratch"), envs: map[string][]string{}, runs: map[string]*activity{}, pages: map[*Page]bool{}, dirty: map[string]bool{}}
	if err := os.MkdirAll(p.scratch, 0o700); err != nil {
		return nil, err
	}
	p.data.Settings = defaults()
	for name, v := range map[string]any{padsFile: &p.data, historyFile: &p.history} {
		if err := state.Load(dir, name, v); err != nil {
			// Keep the damaged file for the person, and start without it
			aside := filepath.Join(dir, name+".damaged")
			_ = os.Rename(filepath.Join(dir, name), aside)
			log.Printf("%v; it was moved to %s", err, aside)
			if name == padsFile {
				p.data = saved{Settings: defaults()}
			} else {
				p.history = nil
			}
		}
	}
	p.data.Settings.fix()
	p.data.Env = env.Basic(environ)
	return p, nil
}

// Close stops what runs and saves
func (p *Pads) Close() {
	p.mu.Lock()
	active := []*activity{}
	for _, a := range p.runs {
		if a.run != nil {
			active = append(active, a)
		}
	}
	p.mu.Unlock()
	for _, a := range active {
		a.run.Stop()
	}
	for _, a := range active {
		select {
		case <-a.run.Done():
		case <-time.After(5 * time.Second):
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	p.save()
	for pg := range p.pages {
		p.drop(pg)
	}
}

// later saves a file soon, so typing doesn't write one per letter. The caller
// holds the lock.
func (p *Pads) later(name string) {
	p.dirty[name] = true
	if p.timer == nil && !p.closed {
		p.timer = time.AfterFunc(saveAfter, func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			p.save()
		})
	}
}

func (p *Pads) save() {
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	for name := range p.dirty {
		var v any = p.data
		if name == historyFile {
			v = p.history
		}
		if err := state.Save(p.dir, name, v); err != nil {
			log.Printf("can't save %s: %v", name, err)
			continue
		}
		delete(p.dirty, name)
	}
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (p *Pads) pad(id string) *Pad {
	for _, x := range p.data.Pads {
		if x.ID == id {
			return x
		}
	}
	return nil
}

func (p *Pads) project(id string) *Project {
	for _, x := range p.data.Projects {
		if x.ID == id {
			return x
		}
	}
	return nil
}

// ---------- opening ----------

// Request is what `tinkpad` asks for
type Request struct {
	Dir   string   `json:"dir"`
	Kind  string   `json:"kind"`  // what the person typed, or empty
	Plain bool     `json:"plain"` // leave the project out
	Env   []string `json:"env"`
}

// Opened answers it
type Opened struct {
	Pad     string `json:"pad"`
	Kind    string `json:"kind"`              // its name, or empty for a pad without a language
	Project string `json:"project,omitempty"` // the project's name
	Root    string `json:"root,omitempty"`
	Pages   int    `json:"pages"` // how many pages show it already
}

// Open finds the pad that fits, or makes it, and shows it in every open page
func (p *Pads) Open(r Request) (Opened, error) {
	var kind lang.Kind
	if r.Kind != "" {
		k, ok := lang.Parse(r.Kind)
		if !ok {
			return Opened{}, fmt.Errorf("Tinkpad doesn't know %q. It runs %s", r.Kind, Names())
		}
		kind = k
	}
	var found *detect.Project
	if !r.Plain {
		found = detect.Find(r.Dir)
	}
	fits := func(id string) bool { return found != nil && slices.Contains(found.Kinds, id) }
	switch {
	case kind.ID == "" && found != nil:
		kind, _ = lang.KindOf(found.Kinds[0])
	case kind.ID == "javascript" && fits("node"):
		kind, _ = lang.KindOf("node")
	case kind.ID == "node" && !fits("node"):
		kind, _ = lang.KindOf("javascript")
		found = nil
	case kind.Project && !fits(kind.ID):
		return Opened{}, fmt.Errorf("there's no %s project in %s or above it", kind.Name, r.Dir)
	case kind.ID != "" && !fits(kind.ID):
		found = nil
	}

	environ := slices.DeleteFunc(slices.Clone(r.Env), func(kv string) bool { return strings.HasPrefix(kv, "TINKPAD_") })
	p.mu.Lock()
	defer p.mu.Unlock()
	var proj *Project
	if found != nil {
		proj = p.remember(*found)
		proj.Env = env.Basic(environ)
		p.envs[proj.ID] = environ
	} else if len(environ) > 0 {
		p.data.Env = env.Basic(environ)
	}

	project := ""
	if proj != nil {
		project = proj.ID
	}
	pad := p.fitting(kind.ID, project)
	if pad == nil {
		pad = p.add(kind.ID, project)
	}
	pad.Used = time.Now()
	p.changed()
	p.tell(message{"t": "focus", "pad": pad.ID})
	out := Opened{Pad: pad.ID, Kind: kind.Name, Pages: len(p.pages)}
	if proj != nil {
		out.Project, out.Root = proj.Name, proj.Root
	}
	return out, nil
}

// fitting finds a pad to show again: the project's latest, or one without a
// project that nothing was written in
func (p *Pads) fitting(kind, project string) *Pad {
	var best *Pad
	for _, x := range p.data.Pads {
		if x.Kind == kind && x.Project == project && (project != "" || strings.TrimSpace(x.Code) == "") && (best == nil || x.Used.After(best.Used)) {
			best = x
		}
	}
	return best
}

func (p *Pads) add(kind, project string) *Pad {
	pad := &Pad{ID: newID(), Kind: kind, Project: project, Used: time.Now()}
	p.data.Pads = append(p.data.Pads, pad)
	return pad
}

func (p *Pads) remember(d detect.Project) *Project {
	proj := p.project(d.ID)
	if proj == nil {
		proj = &Project{}
		p.data.Projects = append(p.data.Projects, proj)
	}
	proj.Project, proj.Opened = d, time.Now()
	return proj
}

// Names lists what can be typed after `tinkpad`
func Names() string {
	ids := make([]string, len(lang.Kinds))
	for i, k := range lang.Kinds {
		ids[i] = k.ID
	}
	return strings.Join(ids[:len(ids)-1], ", ") + " and " + ids[len(ids)-1]
}

// ---------- pads ----------

func (p *Pads) check(kind, project string) error {
	if kind == "" && project == "" {
		return nil
	}
	k, ok := lang.KindOf(kind)
	if !ok {
		return fmt.Errorf("Tinkpad doesn't know %q", kind)
	}
	if project == "" {
		if k.Project {
			return fmt.Errorf("a %s pad needs a project", k.Name)
		}
		return nil
	}
	proj := p.project(project)
	if proj == nil {
		return ErrNotFound
	}
	if !slices.Contains(proj.Kinds, kind) {
		return fmt.Errorf("%s isn't a %s project", proj.Name, k.Name)
	}
	return nil
}

// New makes a pad. An empty kind asks for the language later.
func (p *Pads) New(kind, project, code string) (*Pad, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.check(kind, project); err != nil {
		return nil, err
	}
	if len(code) > maxCode {
		return nil, errors.New("that is too long for a pad")
	}
	pad := p.add(kind, project)
	pad.Code = code
	p.changed()
	out := *pad
	return &out, nil
}

// Change is an edit to a pad; nil fields stay as they are
type Change struct {
	Kind    *string `json:"kind"`
	Project *string `json:"project"`
	Title   *string `json:"title"`
	Code    *string `json:"code"`
	Page    string  `json:"page"` // who made it, so that page needn't hear of it
}

// Update edits a pad
func (p *Pads) Update(id string, c Change) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	pad := p.pad(id)
	if pad == nil {
		return ErrNotFound
	}
	if c.Kind != nil || c.Project != nil {
		kind, project := pad.Kind, pad.Project
		if c.Kind != nil {
			kind = *c.Kind
		}
		if c.Project != nil {
			project = *c.Project
		}
		if err := p.check(kind, project); err != nil {
			return err
		}
		if a := p.runs[id]; a != nil && a.run != nil && (kind != pad.Kind || project != pad.Project) {
			return ErrBusy
		}
		pad.Kind, pad.Project = kind, project
	}
	if c.Title != nil {
		pad.Title = strings.TrimSpace(firstRunes(*c.Title, 80))
	}
	if c.Code != nil && *c.Code != pad.Code {
		if len(*c.Code) > maxCode {
			return errors.New("that is too long for a pad")
		}
		pad.Code, pad.Used = *c.Code, time.Now()
		p.tell(message{"t": "code", "pad": id, "code": pad.Code, "page": c.Page})
	}
	if c.Kind != nil || c.Project != nil || c.Title != nil {
		p.changed()
	} else {
		p.later(padsFile)
	}
	return nil
}

func firstRunes(s string, n int) string {
	r := []rune(s)
	return string(r[:min(n, len(r))])
}

// Remove closes a pad. What was in it can be brought back.
func (p *Pads) Remove(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.remove(id)
}

func (p *Pads) remove(id string) error {
	i := slices.IndexFunc(p.data.Pads, func(x *Pad) bool { return x.ID == id })
	if i < 0 {
		return ErrNotFound
	}
	pad := p.data.Pads[i]
	p.data.Pads = slices.Delete(p.data.Pads, i, i+1)
	if a := p.runs[id]; a != nil {
		if a.run != nil {
			a.run.Stop()
		}
		delete(p.runs, id)
	}
	if strings.TrimSpace(pad.Code) != "" {
		p.data.Closed = append(p.data.Closed, pad)
		if n := len(p.data.Closed); n > maxClosed {
			p.data.Closed = slices.Delete(p.data.Closed, 0, n-maxClosed)
		}
	}
	p.changed()
	return nil
}

// Reopen brings back a closed pad: the last one when id is empty
func (p *Pads) Reopen(id string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := len(p.data.Closed) - 1
	if id != "" {
		i = slices.IndexFunc(p.data.Closed, func(x *Pad) bool { return x.ID == id })
	}
	if i < 0 {
		return "", ErrNotFound
	}
	pad := p.data.Closed[i]
	p.data.Closed = slices.Delete(p.data.Closed, i, i+1)
	if p.check(pad.Kind, pad.Project) != nil { // its project was forgotten
		k, _ := lang.KindOf(pad.Kind)
		pad.Kind, pad.Project = map[string]string{"node": "javascript", "php": "php", "python": "python", "dart": "dart", "go": "go"}[k.Lang], ""
	}
	pad.Used = time.Now()
	p.data.Pads = append(p.data.Pads, pad)
	p.changed()
	return pad.ID, nil
}

// Order puts the pads in the order given; ones it leaves out come last
func (p *Pads) Order(ids []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	at := func(x *Pad) int {
		if i := slices.Index(ids, x.ID); i >= 0 {
			return i
		}
		return len(ids)
	}
	slices.SortStableFunc(p.data.Pads, func(a, b *Pad) int { return at(a) - at(b) })
	p.changed()
}

// ---------- projects ----------

// AddProject remembers a folder the person typed
func (p *Pads) AddProject(path string) (*detect.Project, error) {
	path = strings.TrimSpace(path)
	if rest, ok := strings.CutPrefix(path, "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == '\\') {
		home, _ := os.UserHomeDir()
		path = filepath.Join(home, rest)
	}
	if !filepath.IsAbs(path) {
		return nil, errors.New("write the whole path, like /Users/me/shop")
	}
	if st, err := os.Stat(path); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("there's no folder %s", path)
	}
	d := detect.Find(path)
	if d == nil {
		return nil, fmt.Errorf("%s isn't a project Tinkpad knows", path)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	proj := p.remember(*d)
	p.changed()
	out := proj.Project
	return &out, nil
}

// Forget takes a project off the list and closes its pads. The project itself
// isn't touched.
func (p *Pads) Forget(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := slices.IndexFunc(p.data.Projects, func(x *Project) bool { return x.ID == id })
	if i < 0 {
		return ErrNotFound
	}
	for _, pad := range slices.Clone(p.data.Pads) {
		if pad.Project == id {
			_ = p.remove(pad.ID)
		}
	}
	p.data.Projects = slices.Delete(p.data.Projects, i, i+1)
	delete(p.envs, id)
	p.changed()
	return nil
}

// refresh looks at the projects again: a package.json may have come or gone.
// The caller holds the lock.
func (p *Pads) refresh() {
	for _, proj := range p.data.Projects {
		if d := detect.At(proj.Root); d != nil {
			proj.Project = *d
		}
	}
}

// environ is what a pad's code gets. The caller holds the lock.
func (p *Pads) environ(pad *Pad) (environ []string, root string, err error) {
	if pad.Project == "" {
		return p.data.Env, "", nil
	}
	proj := p.project(pad.Project)
	if proj == nil {
		return nil, "", ErrNotFound
	}
	if st, err := os.Stat(proj.Root); err != nil || !st.IsDir() {
		return nil, "", fmt.Errorf("the project's folder is gone: %s", proj.Root)
	}
	environ = p.envs[proj.ID]
	if environ == nil {
		environ = proj.Env
	}
	if len(environ) == 0 {
		environ = p.data.Env
	}
	return environ, proj.Root, nil
}

// ---------- languages ----------

// Program says which program runs a pad, or how to get it
type Program struct {
	Lang    string      `json:"lang"`
	Name    string      `json:"name"`
	Path    string      `json:"path,omitempty"`
	Version string      `json:"version,omitempty"`
	Note    string      `json:"note,omitempty"` // the project asks for another version
	Missing bool        `json:"missing,omitempty"`
	Problem string      `json:"problem,omitempty"`
	Hints   []lang.Hint `json:"hints,omitempty"`
	URL     string      `json:"url,omitempty"`
	OS      string      `json:"os"`
}

func (p *Pads) find(l *lang.Lang, environ []string, root, chosen string) (lang.Program, Program) {
	got, err := l.Find(environ, root, chosen)
	out := Program{Lang: l.ID, Name: l.Name, Path: got.Path, Version: got.Version, OS: runtime.GOOS}
	if err != nil {
		out.Problem, out.Missing, out.Path = err.Error(), errors.Is(err, lang.ErrMissing), ""
		out.Hints, out.URL = l.Hints(environ), l.URL
	} else {
		out.Note = l.Asks(root, got)
	}
	return got, out
}

// ProgramOf looks for the program a pad needs
func (p *Pads) ProgramOf(id string) (Program, error) {
	p.mu.Lock()
	pad := p.pad(id)
	if pad == nil {
		p.mu.Unlock()
		return Program{}, ErrNotFound
	}
	k, ok := lang.KindOf(pad.Kind)
	if !ok {
		p.mu.Unlock()
		return Program{}, errors.New("choose a language first")
	}
	environ, root, err := p.environ(pad)
	chosen := p.data.Settings.Programs[k.Lang]
	p.mu.Unlock()
	if err != nil {
		return Program{}, err
	}
	_, out := p.find(lang.Of(k.Lang), environ, root, chosen)
	return out, nil
}

// Programs looks for every language, for pads without a project
func (p *Pads) Programs() []Program {
	p.mu.Lock()
	environ, chosen := p.data.Env, p.data.Settings.Programs
	p.mu.Unlock()
	out := make([]Program, len(lang.Langs))
	var wg sync.WaitGroup
	for i := range lang.Langs {
		wg.Go(func() { _, out[i] = p.find(&lang.Langs[i], environ, "", chosen[lang.Langs[i].ID]) })
	}
	wg.Wait()
	return out
}

// ---------- pages ----------

type message map[string]any

// Page is a browser tab that follows along
type Page struct {
	C    chan []byte // lines of JSON, not to be changed; closed when the page fell behind or Tinkpad ends
	gone bool
}

// Follow adds a page. Its first message is everything there is.
func (p *Pads) Follow(version string) *Page {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.refresh()
	pg := &Page{C: make(chan []byte, 512)}
	runs := map[string]any{}
	for id, a := range p.runs {
		runs[id] = a.view()
	}
	first := p.lists()
	home, _ := os.UserHomeDir()
	first["t"], first["version"], first["kinds"], first["settings"], first["runs"], first["home"] = "state", version, lang.Kinds, p.data.Settings, runs, home
	first["codes"] = p.codes()
	b, _ := json.Marshal(first)
	pg.C <- append(b, '\n')
	if p.closed {
		close(pg.C)
		pg.gone = true
		return pg
	}
	p.pages[pg] = true
	return pg
}

// Leave takes a page away
func (p *Pads) Leave(pg *Page) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.drop(pg)
}

func (p *Pads) drop(pg *Page) {
	if !pg.gone {
		pg.gone = true
		close(pg.C)
	}
	delete(p.pages, pg)
}

// tell sends a message to every page. One that can't keep up is let go: it
// comes back and gets everything afresh. The caller holds the lock.
func (p *Pads) tell(m message) {
	if len(p.pages) == 0 {
		return
	}
	b, err := json.Marshal(m)
	if err != nil {
		log.Printf("can't write a message: %v", err)
		return
	}
	b = append(b, '\n') // here, because the pages share it
	for pg := range p.pages {
		select {
		case pg.C <- b:
		default:
			p.drop(pg)
		}
	}
}

type padView struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Project string `json:"project,omitempty"`
	Title   string `json:"title,omitempty"`
}

type closedView struct {
	padView
	Start string `json:"start"` // how its code begins
}

type projectView struct {
	detect.Project
	Opened time.Time `json:"opened"`
}

func (p *Pads) lists() message {
	open, closed, projects := []padView{}, []closedView{}, []projectView{}
	for _, x := range p.data.Pads {
		open = append(open, padView{x.ID, x.Kind, x.Project, x.Title})
	}
	for _, x := range slices.Backward(p.data.Closed) {
		closed = append(closed, closedView{padView{x.ID, x.Kind, x.Project, x.Title}, firstRunes(strings.TrimSpace(x.Code), 80)})
	}
	for _, x := range p.data.Projects {
		projects = append(projects, projectView{x.Project, x.Opened})
	}
	slices.SortFunc(projects, func(a, b projectView) int { return b.Opened.Compare(a.Opened) })
	return message{"t": "lists", "pads": open, "closed": closed, "projects": projects}
}

func (p *Pads) codes() map[string]string {
	m := map[string]string{}
	for _, x := range p.data.Pads {
		m[x.ID] = x.Code
	}
	return m
}

// changed saves the lists and shows them. The caller holds the lock.
func (p *Pads) changed() {
	p.later(padsFile)
	m := p.lists()
	m["codes"] = p.codes()
	p.tell(m)
}

// Numbers are for `tinkpad status`
type Numbers struct {
	Pads     int `json:"pads"`
	Projects int `json:"projects"`
	Running  int `json:"running"`
	Pages    int `json:"pages"`
}

// Count counts
func (p *Pads) Count() Numbers {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := Numbers{Pads: len(p.data.Pads), Projects: len(p.data.Projects), Pages: len(p.pages)}
	for _, a := range p.runs {
		if a.run != nil {
			n.Running++
		}
	}
	return n
}
