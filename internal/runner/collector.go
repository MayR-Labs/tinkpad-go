package runner

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// fixer rewrites what a language says so that it speaks of the person's code
type fixer interface {
	// report rewrites a script's report; false drops it
	report(kind string, data json.RawMessage) (json.RawMessage, bool)
	// stderr rewrites a line, or turns it into an event
	stderr(line string) (text string, ev *Event)
	// finish gives what stderr held back, once the program has ended
	finish(code int) (text string, ev *Event)
}

const (
	flushAfter = 40 * time.Millisecond // text is sent in pieces this far apart
	flushSize  = 32 << 10
)

// collector splits a program's output into text and marked reports, and joins
// small writes so a loop that prints doesn't send an event per line
type collector struct {
	mark  []byte
	limit int
	emit  func(Event)
	fix   fixer
	over  func()

	mu      sync.Mutex
	stream_ string // whose text is waiting
	text    strings.Builder
	timer   *time.Timer
	size    int
	full    bool
	closed  bool
	dd      bool // the pad ended itself with dd()
	streams []*stream
}

func newCollector(mark string, limit int, emit func(Event), fix fixer, over func()) *collector {
	return &collector{mark: []byte("\x1eTP" + mark), limit: limit, emit: emit, fix: fix, over: over}
}

type stream struct {
	c    *collector
	name string
	rest []byte // the start of a mark, a report or a character that isn't complete yet
}

func (c *collector) stream(name string) io.Writer {
	s := &stream{c: c, name: name}
	c.streams = append(c.streams, s)
	return s
}

func (s *stream) Write(p []byte) (int, error) {
	c := s.c
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.full {
		return len(p), nil // keep reading, so the program doesn't hang on a full pipe before it is stopped
	}
	c.size += len(p)
	if c.size > c.limit {
		c.full = true
		c.flush()
		c.over()
		return len(p), nil
	}
	s.rest = append(s.rest, p...)
	s.take(false)
	return len(p), nil
}

// take handles as much of rest as can be understood
func (s *stream) take(last bool) {
	if s.name == "stderr" && s.c.fix != nil {
		s.lines(last)
		return
	}
	for {
		i := bytes.Index(s.rest, s.c.mark)
		if i < 0 {
			break
		}
		end := bytes.IndexByte(s.rest[i:], '\n')
		if end < 0 && !last {
			s.print(s.rest[:i])
			s.rest = s.rest[i:]
			return
		}
		if end < 0 {
			end = len(s.rest) - i
		}
		s.print(s.rest[:i])
		s.report(s.rest[i+len(s.c.mark) : i+end])
		s.rest = s.rest[min(i+end+1, len(s.rest)):]
	}
	keep := 0
	if !last {
		keep = max(partial(s.rest, s.c.mark), cutRune(s.rest))
	}
	s.print(s.rest[:len(s.rest)-keep])
	s.rest = append([]byte(nil), s.rest[len(s.rest)-keep:]...)
}

func (s *stream) lines(last bool) {
	for {
		i := bytes.IndexByte(s.rest, '\n')
		if i < 0 && (!last || len(s.rest) == 0) {
			return
		}
		if i < 0 {
			i = len(s.rest) - 1
		}
		text, ev := s.c.fix.stderr(string(s.rest[:i+1]))
		s.rest = s.rest[i+1:]
		if ev != nil {
			s.c.flush()
			s.c.emit(*ev)
		}
		s.print([]byte(text))
	}
}

// partial is how many of the last bytes of b may be the start of mark
func partial(b, mark []byte) int {
	for n := min(len(b), len(mark)-1); n > 0; n-- {
		if bytes.HasSuffix(b, mark[:n]) {
			return n
		}
	}
	return 0
}

// cutRune is how many of the last bytes of b are a character that isn't whole
func cutRune(b []byte) int {
	for n := 1; n <= min(len(b), utf8.UTFMax-1); n++ {
		c := b[len(b)-n]
		if utf8.RuneStart(c) {
			if c >= utf8.RuneSelf && !utf8.FullRune(b[len(b)-n:]) {
				return n
			}
			return 0
		}
	}
	return 0
}

func (s *stream) print(b []byte) {
	if len(b) == 0 {
		return
	}
	c := s.c
	if c.stream_ != s.name {
		c.flush()
		c.stream_ = s.name
	}
	c.text.Write(bytes.ToValidUTF8(b, []byte("\uFFFD")))
	if c.text.Len() >= flushSize {
		c.flush()
		return
	}
	if c.timer == nil {
		c.timer = time.AfterFunc(flushAfter, func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			if !c.closed {
				c.flush()
			}
		})
	}
}

func (s *stream) report(b []byte) {
	var head struct {
		T string `json:"t"`
	}
	if json.Unmarshal(b, &head) != nil || head.T == "" {
		return
	}
	if head.T == "dd" {
		s.c.dd = true
		return
	}
	data := json.RawMessage(append([]byte(nil), b...))
	if s.c.fix != nil {
		var ok bool
		if data, ok = s.c.fix.report(head.T, data); !ok {
			return
		}
	}
	s.c.flush()
	s.c.emit(Event{T: head.T, Data: data})
}

func (c *collector) flush() {
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	if c.text.Len() == 0 {
		return
	}
	c.emit(Event{T: "out", Stream: c.stream_, Text: c.text.String()})
	c.text.Reset()
}

// close sends what is left. Nothing is sent after it.
func (c *collector) close(code int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.full {
		for _, s := range c.streams {
			s.take(true)
			if s.name == "stderr" && c.fix != nil {
				text, ev := c.fix.finish(code)
				s.print([]byte(text))
				if ev != nil {
					c.flush()
					c.emit(*ev)
				}
			}
		}
	}
	c.flush()
	c.closed = true
}
