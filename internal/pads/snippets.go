package pads

import (
	"path/filepath"

	"github.com/MayR-Labs/tinkpad-go/internal/snippets"
)

const mine = "snippets" // the person's own, in Tinkpad's folder

// Snippets are the ones a pad can choose from
type Snippets struct {
	Mine    []snippets.Snippet `json:"mine"`
	Project []snippets.Snippet `json:"project"`
	Problem string             `json:"problem,omitempty"` // why the project's can't be read
}

// shelf is the folder for a project's snippets, or the person's own
func (p *Pads) shelf(project string) (base, folder string, err error) {
	if project == "" {
		return filepath.Join(p.dir, mine), "", nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	proj := p.project(project)
	if proj == nil {
		return "", "", ErrNotFound
	}
	return proj.Root, snippets.Folder, nil
}

// Snippets lists the person's own, and the project's when there is one
func (p *Pads) Snippets(project string) (Snippets, error) {
	base, folder, _ := p.shelf("")
	own, err := snippets.List(base, folder)
	if err != nil {
		return Snippets{}, err
	}
	out := Snippets{Mine: own, Project: []snippets.Snippet{}}
	if project != "" {
		if base, folder, err = p.shelf(project); err != nil {
			return Snippets{}, err
		}
		shared, err := snippets.List(base, folder)
		if err != nil {
			out.Problem = err.Error()
		} else {
			out.Project = shared
		}
	}
	return out, nil
}

// ToSave is a snippet to keep
type ToSave struct {
	Project, Name, Kind, Code string
	Replace                   bool
}

// SaveSnippet writes one and returns the name of its file
func (p *Pads) SaveSnippet(s ToSave) (string, error) {
	base, folder, err := p.shelf(s.Project)
	if err != nil {
		return "", err
	}
	if s.Kind == "node" { // the same code: whether it has a project is up to where it is opened
		s.Kind = "javascript"
	}
	return snippets.Save(base, folder, s.Name, s.Kind, s.Code, s.Replace)
}

// DeleteSnippet deletes one
func (p *Pads) DeleteSnippet(project, file string) error {
	base, folder, err := p.shelf(project)
	if err != nil {
		return err
	}
	return snippets.Delete(base, folder, file)
}
