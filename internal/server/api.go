package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/MayR-Labs/tinkpad-go/internal/pads"
	"github.com/MayR-Labs/tinkpad-go/internal/runner"
)

func (s *Server) routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", s.page)
	files := http.FileServerFS(s.files)
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if (r.Method != http.MethodGet && r.Method != http.MethodHead) || strings.HasSuffix(r.URL.Path, "/") || path.Base(r.URL.Path) == "index.html" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
	m.HandleFunc("POST /api/session", s.session)
	m.HandleFunc("GET /api/follow", s.follow)

	for pattern, f := range map[string]endpoint{
		"GET /api/status": func(*http.Request) (any, error) { return s.status(), nil },
		"POST /api/open":  s.open,
		"POST /api/link":  func(*http.Request) (any, error) { return Linked{s.linkToAsked()}, nil },
		"POST /api/stop": func(*http.Request) (any, error) {
			now := s.status()
			time.AfterFunc(50*time.Millisecond, s.Quit) // after this answer
			return now, nil
		},

		"POST /api/pads": func(r *http.Request) (any, error) {
			in, err := read[pads.Draft](r)
			if err != nil {
				return nil, err
			}
			return s.pads.New(in)
		},
		"PUT /api/pads/{id}": func(r *http.Request) (any, error) {
			in, err := read[pads.Change](r)
			if err != nil {
				return nil, err
			}
			return nil, s.pads.Update(r.PathValue("id"), in)
		},
		"DELETE /api/pads/{id}": func(r *http.Request) (any, error) { return nil, s.pads.Remove(r.PathValue("id")) },
		"POST /api/reopen": func(r *http.Request) (any, error) {
			in, err := read[struct{ ID string }](r)
			if err != nil {
				return nil, err
			}
			id, err := s.pads.Reopen(in.ID)
			return map[string]string{"id": id}, err
		},
		"PUT /api/order": func(r *http.Request) (any, error) {
			ids, err := read[[]string](r)
			if err == nil {
				s.pads.Order(ids)
			}
			return nil, err
		},

		"GET /api/pads/{id}/program":  func(r *http.Request) (any, error) { return s.pads.ProgramOf(r.PathValue("id")) },
		"GET /api/pads/{id}/versions": func(r *http.Request) (any, error) { return s.pads.VersionsFor(r.PathValue("id")) },
		"PUT /api/pads/{id}/program": func(r *http.Request) (any, error) {
			in, err := read[struct{ For, Path string }](r)
			if err != nil {
				return nil, err
			}
			return nil, s.pads.Choose(r.PathValue("id"), in.For, in.Path)
		},
		"POST /api/pads/{id}/run": func(r *http.Request) (any, error) {
			in, err := read[struct{ Code, Agreed string }](r)
			if err != nil {
				return nil, err
			}
			return nil, s.pads.Run(r.PathValue("id"), in.Code, in.Agreed)
		},
		"POST /api/pads/{id}/stop":  func(r *http.Request) (any, error) { return nil, s.pads.Stop(r.PathValue("id")) },
		"POST /api/pads/{id}/clear": func(r *http.Request) (any, error) { return nil, s.pads.Clear(r.PathValue("id")) },

		"GET /api/programs": func(*http.Request) (any, error) { return s.pads.Programs(), nil },
		"POST /api/projects": func(r *http.Request) (any, error) {
			in, err := read[struct{ Path string }](r)
			if err != nil {
				return nil, err
			}
			return s.pads.AddProject(in.Path)
		},
		"DELETE /api/projects/{id}": func(r *http.Request) (any, error) { return nil, s.pads.Forget(r.PathValue("id")) },

		"POST /api/regex": func(r *http.Request) (any, error) {
			in, err := read[runner.Regex](r)
			if err != nil {
				return nil, err
			}
			return s.pads.Regex(r.Context(), in)
		},

		"GET /api/snippets": func(r *http.Request) (any, error) { return s.pads.Snippets(r.URL.Query().Get("project")) },
		"POST /api/snippets": func(r *http.Request) (any, error) {
			in, err := read[pads.ToSave](r)
			if err != nil {
				return nil, err
			}
			file, err := s.pads.SaveSnippet(in)
			return map[string]string{"file": file}, err
		},
		"DELETE /api/snippets/{file}": func(r *http.Request) (any, error) {
			return nil, s.pads.DeleteSnippet(r.URL.Query().Get("project"), r.PathValue("file"))
		},

		"GET /api/history":         func(*http.Request) (any, error) { return s.pads.History(), nil },
		"GET /api/history/{id}":    func(r *http.Request) (any, error) { return s.pads.OutputOf(r.PathValue("id")) },
		"DELETE /api/history":      func(*http.Request) (any, error) { return nil, s.pads.Unrecord("") },
		"DELETE /api/history/{id}": func(r *http.Request) (any, error) { return nil, s.pads.Unrecord(r.PathValue("id")) },
		"PUT /api/settings": func(r *http.Request) (any, error) {
			in, err := read[json.RawMessage](r)
			if err != nil {
				return nil, err
			}
			set, err := s.pads.Set(in)
			if err != nil {
				return nil, badRequest{err}
			}
			return set, nil
		},
	} {
		m.HandleFunc(pattern, s.api(f))
	}
	m.HandleFunc("/api/", s.api(func(*http.Request) (any, error) { return nil, bad("there's nothing at this address") }))
	return m
}

// session trades a one-time code for the token
func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	in, err := read[struct{ Code string }](r)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if !s.trade(in.Code) {
		fail(w, http.StatusUnauthorized, "unauthorized", "this link was used already or is too old: run `tinkpad` again for a new one")
		return
	}
	reply(w, http.StatusOK, map[string]string{"token": s.token})
}

// Status is what `tinkpad status` shows
type Status struct {
	Version string    `json:"version"`
	PID     int       `json:"pid"`
	Port    int       `json:"port"`
	Started time.Time `json:"started"`
	pads.Numbers
}

func (s *Server) status() Status {
	return Status{Version: s.version, PID: os.Getpid(), Port: s.Port, Started: s.started, Numbers: s.pads.Count()}
}

// Opened answers `tinkpad`
type Opened struct {
	pads.Opened
	Link string `json:"link"` // opens the pad in a browser, once
}

func (s *Server) open(r *http.Request) (any, error) {
	in, err := read[pads.Request](r)
	if err != nil {
		return nil, err
	}
	got, err := s.pads.Open(in)
	if err != nil {
		return nil, err
	}
	if got.Pages == 0 {
		s.mu.Lock()
		s.asked, s.since = got.Pad, time.Now()
		s.mu.Unlock()
	}
	return Opened{got, s.link() + "&pad=" + got.Pad}, nil
}

// Linked answers the Mac app, which shows the pads that are there
type Linked struct {
	Link string `json:"link"`
}

// linkToAsked is a link for the Mac app. `tinkpad` opens a pad and then the
// app, so the app has to show that pad.
func (s *Server) linkToAsked() string {
	link := s.link()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.asked != "" && time.Since(s.since) < time.Minute {
		link += "&pad=" + s.asked
	}
	s.asked = ""
	return link
}

// follow streams what happens, a line of JSON for each. It is a plain request
// and not an EventSource, which couldn't carry the token.
func (s *Server) follow(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) {
		fail(w, http.StatusUnauthorized, "unauthorized", "this page has no key to Tinkpad: run `tinkpad` in a terminal to open one that does")
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	flush := http.NewResponseController(w)
	pg := s.pads.Follow(s.version)
	defer s.pads.Leave(pg)
	beat := time.NewTicker(20 * time.Second)
	defer beat.Stop()
	for {
		line := []byte("{}\n")
		select {
		case <-r.Context().Done():
			return
		case b, ok := <-pg.C:
			if !ok {
				return
			}
			line = b
		case <-beat.C: // finds out about pages that are gone
		}
		if _, err := w.Write(line); err != nil || flush.Flush() != nil {
			return
		}
	}
}
