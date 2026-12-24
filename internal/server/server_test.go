package server

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MayR-Labs/tinkpad-go/internal/pads"
)

func start(t *testing.T) *Server {
	t.Helper()
	p, err := pads.Load(t.TempDir(), os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	s := New(p, "test")
	if err := s.Listen(0); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = s.Serve(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; p.Close() })
	return s
}

func (s *Server) ask(t *testing.T, method, path, body string, change func(*http.Request)) (int, string) {
	t.Helper()
	r, _ := http.NewRequest(method, "http://127.0.0.1:"+strconv.Itoa(s.Port)+path, strings.NewReader(body))
	r.Header.Set(TokenHeader, s.token)
	if change != nil {
		change(r)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestEveryRouteNeedsTheToken(t *testing.T) {
	s := start(t)
	for _, route := range strings.Split("GET status|POST open|POST link|POST stop|POST pads|PUT pads/x|DELETE pads/x|POST reopen|PUT order|GET pads/x/program|POST pads/x/run|POST pads/x/stop|POST pads/x/clear|GET programs|POST projects|DELETE projects/x|GET history|DELETE history|DELETE history/x|PUT settings|GET follow|GET nothing", "|") {
		method, path, _ := strings.Cut(route, " ")
		for _, token := range []string{"", "wrong", s.token[:len(s.token)-1]} {
			if code, body := s.ask(t, method, "/api/"+path, "{}", func(r *http.Request) { r.Header.Set(TokenHeader, token) }); code != http.StatusUnauthorized {
				t.Errorf("%s with token %q: %d %s", route, token, code, body)
			}
		}
	}
}

func TestOtherSitesAreRefused(t *testing.T) {
	s := start(t)
	own := "http://localhost:" + strconv.Itoa(s.Port)
	for name, c := range map[string]struct {
		change func(*http.Request)
		want   int
	}{
		"plain":          {nil, 200},
		"own page":       {func(r *http.Request) { r.Host = own[7:]; r.Header.Set("Origin", own) }, 200},
		"rebound name":   {func(r *http.Request) { r.Host = "evil.example:" + strconv.Itoa(s.Port) }, 403},
		"rebound suffix": {func(r *http.Request) { r.Host = "localhost.evil.example" }, 403},
		"other site":     {func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }, 403},
		"no origin":      {func(r *http.Request) { r.Header.Set("Origin", "null") }, 403},
		"other port":     {func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:1") }, 403},
		"cross-site":     {func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, 403},
		"same-site":      {func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") }, 403},
	} {
		if code, body := s.ask(t, "GET", "/api/status", "", c.change); code != c.want {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
}

// `tinkpad` opens a pad and then the Mac app, which has to show that pad, once
func TestLinkShowsThePadAskedFor(t *testing.T) {
	s := start(t)
	link := func() string {
		var l Linked
		_, body := s.ask(t, "POST", "/api/link", "", nil)
		if err := json.Unmarshal([]byte(body), &l); err != nil || !strings.Contains(l.Link, "#code=") {
			t.Fatalf("%v %s", err, body)
		}
		return l.Link
	}
	if l := link(); strings.Contains(l, "&pad=") {
		t.Errorf("nothing was opened yet: %s", l)
	}
	var o Opened
	_, body := s.ask(t, "POST", "/api/open", `{"kind":"python","plain":true}`, nil)
	if err := json.Unmarshal([]byte(body), &o); err != nil {
		t.Fatal(err)
	}
	if l := link(); !strings.HasSuffix(l, "&pad="+o.Pad) {
		t.Errorf("not the pad: %s", l)
	}
	if l := link(); strings.Contains(l, "&pad=") {
		t.Errorf("it was shown already: %s", l)
	}
}

func TestOnlyThisComputer(t *testing.T) {
	s := start(t)
	for _, ln := range s.lns {
		if !ln.Addr().(*net.TCPAddr).IP.IsLoopback() {
			t.Errorf("listens on %s", ln.Addr())
		}
	}
}

func TestCodeWorksOnce(t *testing.T) {
	s := start(t)
	_, code, _ := strings.Cut(s.link(), "#code=")
	other := s.link() // a second link doesn't break the first
	if status, body := s.ask(t, "POST", "/api/session", `{"code":"`+code+`"}`, nil); status != 200 || !strings.Contains(body, s.token) {
		t.Fatalf("%d %s", status, body)
	}
	if status, _ := s.ask(t, "POST", "/api/session", `{"code":"`+code+`"}`, nil); status != 401 {
		t.Errorf("used twice: %d", status)
	}
	if status, _ := s.ask(t, "POST", "/api/session", `{"code":""}`, nil); status != 401 {
		t.Errorf("empty: %d", status)
	}
	if strings.Contains(other, s.token) {
		t.Error("the link holds the token")
	}
}

func TestPage(t *testing.T) {
	s := start(t)
	r, err := http.Get(s.Address())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	csp := r.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "unsafe") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("policy: %s", csp)
	}
	if strings.Contains(string(b), s.token) || strings.Contains(string(b), "__NONCE__") {
		t.Error("the page holds the token, or no nonce")
	}
}

// followed reads the stream until a message fits
func (s *Server) followed(t *testing.T) func(fits func(map[string]any) bool) map[string]any {
	t.Helper()
	r, _ := http.NewRequest("GET", "http://127.0.0.1:"+strconv.Itoa(s.Port)+"/api/follow", nil)
	r.Header.Set(TokenHeader, s.token)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	res, err := http.DefaultClient.Do(r.WithContext(ctx))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); res.Body.Close() })
	lines := bufio.NewReader(res.Body)
	return func(fits func(map[string]any) bool) map[string]any {
		t.Helper()
		for {
			b, err := lines.ReadBytes('\n')
			if err != nil {
				t.Fatalf("the stream ended: %v", err)
			}
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			if fits(m) {
				return m
			}
		}
	}
}

func TestRunAndFollow(t *testing.T) {
	s := start(t)
	next := s.followed(t)
	next(func(m map[string]any) bool { return m["t"] == "state" })
	code, body := s.ask(t, "POST", "/api/pads", `{"kind":"python"}`, nil)
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	var pad struct{ ID string }
	_ = json.Unmarshal([]byte(body), &pad)
	next(func(m map[string]any) bool { return m["t"] == "lists" && len(m["pads"].([]any)) == 1 })

	if _, p := s.ask(t, "GET", "/api/pads/"+pad.ID+"/program", "", nil); strings.Contains(p, `"problem"`) {
		t.Skip("Python isn't installed")
	}
	if code, body := s.ask(t, "POST", "/api/pads/"+pad.ID+"/run", `{"code":"print('hi')\n6 * 7"}`, nil); code != 204 {
		t.Fatalf("%d %s", code, body)
	}
	kind := func(k string) func(map[string]any) bool {
		return func(m map[string]any) bool {
			e, _ := m["event"].(map[string]any)
			return e != nil && e["t"] == k
		}
	}
	next(func(m map[string]any) bool { return m["t"] == "began" })
	next(kind("out"))
	if v := next(kind("value")); !strings.Contains(toJSON(v), `"42"`) {
		t.Errorf("%v", v)
	}
	if end := next(kind("end")); !strings.Contains(toJSON(end), `"done"`) {
		t.Errorf("%v", end)
	}

	// a run that has to be stopped, seen by a page that comes later
	s.ask(t, "POST", "/api/pads/"+pad.ID+"/run", `{"code":"import time\nprint('up', flush=True)\ntime.sleep(60)"}`, nil)
	next(kind("out"))
	if code, _ := s.ask(t, "POST", "/api/pads/"+pad.ID+"/run", `{"code":"1"}`, nil); code != http.StatusConflict {
		t.Errorf("ran twice at once: %d", code)
	}
	late := s.followed(t)(func(m map[string]any) bool { return m["t"] == "state" })
	if !strings.Contains(toJSON(late["runs"]), `"running":true`) || !strings.Contains(toJSON(late["runs"]), "up") {
		t.Errorf("a new page doesn't see the run: %v", late["runs"])
	}
	s.ask(t, "POST", "/api/pads/"+pad.ID+"/stop", "", nil)
	if end := next(kind("end")); !strings.Contains(toJSON(end), `"stopped"`) {
		t.Errorf("%v", end)
	}
	if _, h := s.ask(t, "GET", "/api/history", "", nil); strings.Count(h, `"id"`) != 2 {
		t.Errorf("history: %s", h)
	}
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
