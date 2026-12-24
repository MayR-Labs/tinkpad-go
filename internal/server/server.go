// Package server serves the web UI and its JSON API on this computer only.
//
// Whoever can call this API can run code, so it guards against other computers
// (it listens on loopback), other users of this one (every call needs a token
// made for this run), and other websites open in the same browser (Host and
// Origin have to be this server's own, which also defeats DNS rebinding).
package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MayR-Labs/tinkpad-go/internal/pads"
	"github.com/MayR-Labs/tinkpad-go/internal/snippets"
	"github.com/MayR-Labs/tinkpad-go/internal/web"
)

// TokenHeader carries the token of this run
const TokenHeader = "X-Tinkpad-Token"

// DefaultPort is tried first
const DefaultPort = 4070

// Server is the daemon's face
type Server struct {
	pads    *pads.Pads
	version string
	token   string
	started time.Time
	files   fs.FS
	handler http.Handler
	quit    chan struct{} // closed when someone asks the daemon to stop
	once    sync.Once

	Port int
	lns  []net.Listener

	mu    sync.Mutex
	codes map[string]time.Time // each is exchanged once for the token
	asked string               // the pad that was opened last, while no page was there to show it
	since time.Time
}

// New makes a server
func New(p *pads.Pads, version string) *Server {
	s := &Server{pads: p, version: version, token: random(), started: time.Now(), files: web.Files(), quit: make(chan struct{}), codes: map[string]time.Time{}}
	s.handler = s.routes()
	return s
}

func random() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Token is what every call has to carry
func (s *Server) Token() string { return s.token }

// Listen takes the port, or the next free one when another program has it
func (s *Server) Listen(port int) error {
	for p := port; p < port+100 && p <= 65535; p++ {
		lns, err := listen(p)
		if err == nil {
			s.use(lns)
			return nil
		}
		if p == 0 {
			return err
		}
	}
	lns, err := listen(0)
	if err != nil {
		return fmt.Errorf("no port is free: %w", err)
	}
	s.use(lns)
	return nil
}

func (s *Server) use(lns []net.Listener) {
	s.lns, s.Port = lns, lns[0].Addr().(*net.TCPAddr).Port
}

// listen takes a port on both loopback addresses. "localhost" may mean either,
// so one of them being busy makes the port busy.
func listen(port int) ([]net.Listener, error) {
	four, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	lns := []net.Listener{four}
	port = four.Addr().(*net.TCPAddr).Port
	six, err := net.Listen("tcp6", net.JoinHostPort("::1", strconv.Itoa(port)))
	if err == nil {
		return append(lns, six), nil
	}
	if probe, perr := net.Listen("tcp6", "[::1]:0"); perr == nil { // IPv6 works here, so the port is taken
		probe.Close()
		four.Close()
		return nil, err
	}
	return lns, nil
}

// Address is where the UI is, without a key to it
func (s *Server) Address() string { return Address(s.Port) }

// Address is where the UI is on a port
func Address(port int) string { return "http://localhost:" + strconv.Itoa(port) }

// link opens the UI from any browser on this computer. It holds a code that
// works once, for a short time, instead of the token: other users can see the
// arguments of the program that opens the browser. Browsers never send what
// follows the #, so it stays out of logs too.
func (s *Server) link() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for c, ends := range s.codes {
		if now.After(ends) {
			delete(s.codes, c)
		}
	}
	code := random()
	s.codes[code] = now.Add(10 * time.Minute)
	return s.Address() + "/#code=" + code
}

func (s *Server) trade(code string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ends, ok := s.codes[code]
	delete(s.codes, code)
	return ok && time.Now().Before(ends)
}

// Serve answers until ctx ends or someone asks the daemon to stop
func (s *Server) Serve(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	h := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, ErrorLog: log.New(io.Discard, "", 0),
		BaseContext: func(net.Listener) context.Context { return ctx }}
	errs := make(chan error, len(s.lns))
	for _, ln := range s.lns {
		go func() { errs <- h.Serve(ln) }()
	}
	var err error
	select {
	case <-ctx.Done():
	case <-s.quit:
	case err = <-errs:
	}
	cancel() // ends the event streams, which would otherwise hold Shutdown up
	stop, done := context.WithTimeout(context.Background(), 3*time.Second)
	defer done()
	if herr := h.Shutdown(stop); herr != nil {
		h.Close()
	}
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	return err
}

// Quit asks Serve to end
func (s *Server) Quit() { s.once.Do(func() { close(s.quit) }) }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if p := recover(); p != nil {
			if p == http.ErrAbortHandler {
				panic(p)
			}
			log.Printf("a bug while answering %s: %v\n%s", r.URL.Path, p, debug.Stack())
			fail(w, http.StatusInternalServerError, "bug", "Tinkpad hit a bug: `tinkpad status` says where its log is")
		}
	}()
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	if err := local(r); err != nil {
		fail(w, http.StatusForbidden, "forbidden", err.Error())
		return
	}
	s.handler.ServeHTTP(w, r)
}

// local checks that the request was made to this computer, by this server's
// own page or by the command line
func local(r *http.Request) error {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return errors.New("Tinkpad only answers on localhost")
	}
	if o := r.Header.Get("Origin"); o != "" {
		if u, err := url.Parse(o); err != nil || u.Scheme != "http" || u.Host != r.Host {
			return errors.New("requests from other websites aren't allowed")
		}
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		if strings.HasPrefix(r.URL.Path, "/api/") {
			return errors.New("requests from other websites aren't allowed")
		}
	}
	return nil
}

func (s *Server) authorized(r *http.Request) bool {
	return subtle.ConstantTimeCompare([]byte(r.Header.Get(TokenHeader)), []byte(s.token)) == 1
}

var plainWord = regexp.MustCompile(`^[a-z]{1,20}$`)

// page serves index.html with the person's theme already in place, so it
// doesn't flash, and a nonce that lets the editor add its styles
func (s *Server) page(w http.ResponseWriter, _ *http.Request) {
	b, err := fs.ReadFile(s.files, "index.html")
	if err != nil {
		http.Error(w, "the UI isn't built into this copy of Tinkpad", http.StatusInternalServerError)
		return
	}
	nonce, look := random(), s.pads.Settings()
	attrs := `<html lang="en"`
	if look.Theme != "system" && plainWord.MatchString(look.Theme) {
		attrs += ` data-theme="` + look.Theme + `"`
	}
	if plainWord.MatchString(look.Accent) {
		attrs += ` data-accent="` + look.Accent + `"`
	}
	b = bytes.Replace(b, []byte(`<html lang="en"`), []byte(attrs), 1)
	b = bytes.ReplaceAll(b, []byte("__NONCE__"), []byte(nonce))
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'nonce-"+nonce+"'; img-src 'self' data:; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	_, _ = w.Write(b)
}

// ---------- answers ----------

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func fail(w http.ResponseWriter, status int, code, msg string) {
	reply(w, status, map[string]string{"error": code, "message": msg})
}

type badRequest struct{ error }

func bad(format string, a ...any) error { return badRequest{fmt.Errorf(format, a...)} }

func failure(err error) (status int, code string) {
	var b badRequest
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &b):
		return http.StatusBadRequest, "bad_request"
	case errors.As(err, &tooBig):
		return http.StatusRequestEntityTooLarge, "too_large"
	case errors.Is(err, pads.ErrNotFound), errors.Is(err, snippets.ErrNotFound):
		return http.StatusNotFound, "not_found"
	case errors.Is(err, pads.ErrBusy):
		return http.StatusConflict, "busy"
	case errors.Is(err, snippets.ErrExists):
		return http.StatusConflict, "exists"
	case errors.As(err, new(pads.LiveError)):
		return http.StatusConflict, "live"
	}
	return http.StatusUnprocessableEntity, "failed"
}

// endpoint answers with JSON. A nil value is an empty answer.
type endpoint func(r *http.Request) (any, error)

func (s *Server) api(f endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.authorized(r) {
			fail(w, http.StatusUnauthorized, "unauthorized", "this page has no key to Tinkpad: run `tinkpad` in a terminal to open one that does")
			return
		}
		v, err := f(r)
		if err != nil {
			status, code := failure(err)
			fail(w, status, code, err.Error())
			return
		}
		if v == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		reply(w, http.StatusOK, v)
	}
}

const maxBody = 16 << 20

func read[T any](r *http.Request) (T, error) {
	var v T
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return v, err
		}
		return v, bad("the request can't be read: %v", err)
	}
	return v, nil
}
