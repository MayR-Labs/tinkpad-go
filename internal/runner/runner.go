// Package runner runs a pad's code with the language's own program and turns
// what it does into events: text it prints, values, errors, database queries.
//
// The code runs in a process of its own, from a private temporary folder, with
// a small script beside it that shows the last value and reports errors. That
// script speaks through marked lines in the output, so values and text keep
// their order.
package runner

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/MayR-Labs/tinkpad-go/internal/env"
	"github.com/MayR-Labs/tinkpad-go/internal/lang"
)

//go:embed scripts
var scripts embed.FS

// MaxOutput is how much a run may print before it is stopped
const MaxOutput = 5 << 20

// Event is one thing a run did
type Event struct {
	T string `json:"t"` // out, value, error, query, note, end

	// out
	Stream string `json:"stream,omitempty"` // stdout or stderr
	Text   string `json:"text,omitempty"`   // also note

	// value, error, query: what the script reported
	Data json.RawMessage `json:"data,omitempty"`

	// end
	Code   int    `json:"code,omitempty"`
	Millis int64  `json:"ms,omitempty"`
	Reason string `json:"reason,omitempty"` // done, failed, stopped, timeout, output
}

// Spec is what to run
type Spec struct {
	Kind    lang.Kind
	Code    string
	Program lang.Program
	Root    string // the project's folder, or empty
	Dir     string // where to run when there is no project
	Env     []string
	Timeout time.Duration // 0 for none
	Limit   int           // most bytes of output; 0 for MaxOutput
}

// Run is one that has started
type Run struct {
	cancel context.CancelCauseFunc
	done   chan struct{}
}

var (
	errStopped = errors.New("stopped")
	errTimeout = errors.New("timeout")
	errOutput  = errors.New("output")
)

// Stop ends the run and everything it started
func (r *Run) Stop() { r.cancel(errStopped) }

// Done is closed after the last event
func (r *Run) Done() <-chan struct{} { return r.done }

// Start runs a pad. emit gets the events in order, one call at a time; the
// last one is always "end".
func Start(spec Spec, emit func(Event)) (*Run, error) {
	dir, err := os.MkdirTemp("", "tinkpad-")
	if err != nil {
		return nil, fmt.Errorf("can't make a temporary folder: %w", err)
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	nonce := make([]byte, 12)
	_, _ = rand.Read(nonce)
	mark := hex.EncodeToString(nonce)
	job, err := prepare(spec, dir, mark)
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}

	ctx, cancel := context.WithCancelCause(context.Background())
	limit := spec.Limit
	if limit == 0 {
		limit = MaxOutput
	}
	out := newCollector(mark, limit, emit, job.fix, func() { cancel(errOutput) })

	c := exec.Command(job.path, job.args...)
	c.Dir = spec.Root
	if c.Dir == "" {
		c.Dir = spec.Dir
	}
	c.Env = job.env
	c.Stdout, c.Stderr = out.stream("stdout"), out.stream("stderr")
	c.WaitDelay = 2 * time.Second // for something it left behind that still holds the output open

	var began time.Time
	begin := func() (wait func() error, err error) {
		began = time.Now()
		wait, err = follow(ctx, c)
		if err == nil && spec.Timeout > 0 {
			t := time.AfterFunc(spec.Timeout, func() { cancel(errTimeout) })
			context.AfterFunc(ctx, func() { t.Stop() })
		}
		return wait, err
	}
	var wait func() error
	if job.build == nil {
		if wait, err = begin(); err != nil {
			cancel(nil)
			os.RemoveAll(dir)
			return nil, err
		}
	}

	r := &Run{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(r.done)
		end := Event{T: "end", Reason: "done"}
		var err error
		if job.build != nil { // its time isn't the pad's: the first build of a package can be long
			began = time.Now()
			if !job.build(ctx, emit) {
				end.Code = 1
			} else if wait, err = begin(); err != nil {
				emit(Event{T: "out", Stream: "stderr", Text: err.Error() + "\n"})
				end.Code = 1
			}
		}
		if wait != nil {
			err = wait()
			if c.ProcessState != nil {
				end.Code = c.ProcessState.ExitCode()
			}
		}
		why := context.Cause(ctx)
		cancel(nil)
		out.close(end.Code)
		end.Millis = max(1, time.Since(began).Milliseconds())
		switch {
		case errors.Is(why, errStopped), errors.Is(why, errTimeout), errors.Is(why, errOutput):
			end.Reason = why.Error()
		case out.dd: // dd() ends with a failure code on purpose
		case end.Code != 0 || (err != nil && !errors.Is(err, exec.ErrWaitDelay)):
			end.Reason = "failed"
		}
		os.RemoveAll(dir)
		emit(end)
	}()
	return r, nil
}

// follow starts a program that ends when ctx does. wait returns once it and
// what it started are gone.
func follow(ctx context.Context, c *exec.Cmd) (wait func() error, err error) {
	group(c)
	if err := c.Start(); err != nil {
		return nil, fmt.Errorf("can't start %s: %w", c.Path, err)
	}
	ended := make(chan struct{})
	var killing sync.WaitGroup
	killing.Go(func() {
		select {
		case <-ended:
		case <-ctx.Done():
			kill(c, ended)
		}
	})
	return func() error {
		err := c.Wait()
		close(ended)
		killing.Wait()
		sweep(c) // whatever it started and left running
		return err
	}, nil
}

func runEnv(environ []string) []string {
	pairs := []string{"PYTHONIOENCODING", "utf-8", "PYTHONUNBUFFERED", "1"}
	if env.Get(environ, "NO_COLOR") == "" {
		pairs = append(pairs, "FORCE_COLOR", "1")
	}
	return env.With(environ, pairs...)
}

// job is how to run a pad
type job struct {
	path  string
	args  []string
	env   []string
	fix   fixer
	build func(ctx context.Context, emit func(Event)) bool // what comes first, if anything
}

// prepare writes the files of a run and says how to start it
func prepare(spec Spec, dir, mark string) (job, error) {
	j := job{path: spec.Program.Path, env: runEnv(spec.Env)}
	put := func(name, text string) error {
		return os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600)
	}
	if spec.Kind.Lang == "go" {
		b, err := newGoBuild(spec, dir, mark)
		if err != nil {
			return j, err
		}
		j.path, j.env, j.fix, j.build = b.program(), b.environ, b.fix, b.run
		return j, nil
	}
	files := map[string][]string{"node": {"run.cjs"}, "php": {"run.php", "dump.php"}, "python": {"run.py"}, "dart": {"run.dart", "tinkpad.dart"}}[spec.Kind.Lang]
	if files == nil {
		return j, fmt.Errorf("Tinkpad doesn't know how to run %s on %s", spec.Kind.Name, runtime.GOOS)
	}
	for _, name := range files {
		b, err := scripts.ReadFile("scripts/" + name)
		if err == nil {
			err = put(name, string(b))
		}
		if err != nil {
			return j, err
		}
	}
	run := filepath.Join(dir, files[0])
	switch spec.Kind.Lang {
	case "node":
		j.args = []string{run, filepath.Join(dir, "pad.js"), mark, spec.Root}
		return j, put("pad.js", spec.Code)
	case "php":
		j.args = []string{run, filepath.Join(dir, "pad.php"), mark, spec.Root, spec.Kind.ID}
		return j, put("pad.php", spec.Code)
	case "python":
		j.args = []string{run, filepath.Join(dir, "pad.py"), mark, spec.Root, spec.Kind.ID}
		return j, put("pad.py", spec.Code)
	}
	pad := dartPad(spec.Code, spec.Root)
	if spec.Root != "" {
		config := filepath.Join(spec.Root, ".dart_tool", "package_config.json")
		if _, err := os.Stat(config); err == nil {
			j.args = append(j.args, "--packages="+config)
		}
	}
	j.args, j.fix = append(j.args, run, mark), &dartFixer{lines: pad.lines}
	return j, put("pad.dart", pad.text)
}
