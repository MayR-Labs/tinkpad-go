package pads

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MayR-Labs/tinkpad-go/internal/runner"
)

func out(text string) []runner.Event {
	return []runner.Event{{T: "out", Stream: "stdout", Text: text}, {T: "query", Data: json.RawMessage(`{"sql":"x"}`)}, {T: "end", Reason: "done", Millis: 3}}
}

func TestOutputIsKept(t *testing.T) {
	home := t.TempDir()
	p := load(t, home)
	put := func(code, text string) string {
		p.mu.Lock()
		defer p.mu.Unlock()
		e := &Entry{ID: newID(), Kind: "php", Code: code}
		p.record(e, out(text))
		return e.ID
	}
	files := func() int { f, _ := os.ReadDir(filepath.Join(home, outputDir)); return len(f) }
	first := put("a", "one")
	again := put("a", "one")
	other := put("a", "two")
	if h := p.History(); len(h) != 2 || h[1].ID != again || files() != 2 {
		t.Errorf("the same code with another output belongs beside it: %+v, %d files", h, files())
	}
	if _, err := p.OutputOf(first); err == nil {
		t.Error("the entry that was replaced is still there")
	}
	long := put("b", strings.Repeat("é", maxKept))
	k, err := p.OutputOf(long)
	if err != nil || !k.Cut || len(k.Events) != 2 || k.Events[1].T != "end" || len(k.Events[0].Text) != maxKept {
		t.Errorf("cut: %v, %d events, cut %v", err, len(k.Events), k.Cut)
	}
	_ = os.WriteFile(filepath.Join(home, outputDir, "lost.json"), []byte("{}"), 0o600)
	p.Close()

	p = load(t, home)
	defer p.Close()
	if k, err := p.OutputOf(other); err != nil || k.Cut || k.Events[0].Text != "two" || len(k.Events) != 3 {
		t.Errorf("after a restart: %+v %v", k, err)
	}
	if files() != 3 {
		t.Errorf("%d files after a restart", files())
	}
	if _, err := p.OutputOf("../pads"); err == nil {
		t.Error("read a file that isn't an output")
	}
	_ = p.Unrecord(long)
	for range maxHistory + 5 {
		put(newID(), "x")
	}
	if len(p.History()) != maxHistory || files() != maxHistory {
		t.Errorf("%d entries and %d files", len(p.History()), files())
	}
	if _, err := p.Set(json.RawMessage(`{"keepOutput":false}`)); err != nil || files() != 0 {
		t.Errorf("turned off: %v, %d files", err, files())
	}
	put("c", "x")
	if h := p.History(); files() != 0 || h[0].Output || len(h) != maxHistory {
		t.Error("an output was kept although that is off")
	}
	_ = p.Unrecord("")
}

// Settings from before there was a switch keep outputs
func TestOldSettingsKeepOutput(t *testing.T) {
	home := t.TempDir()
	_ = os.WriteFile(filepath.Join(home, padsFile), []byte(`{"settings":{"theme":"dark"}}`), 0o600)
	p := load(t, home)
	defer p.Close()
	if s := p.Settings(); !s.KeepOutput || s.Theme != "dark" {
		t.Errorf("%+v", s)
	}
}
