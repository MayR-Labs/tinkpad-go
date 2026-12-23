package state

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOneInstance(t *testing.T) {
	dir := t.TempDir()
	if in, err := Running(dir); in != nil || err != nil {
		t.Fatalf("nothing runs yet: %v %v", in, err)
	}
	release, err := Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(dir); !errors.Is(err, ErrRunning) {
		t.Errorf("a second one got in: %v", err)
	}
	if _, err := Running(dir); !errors.Is(err, ErrStarting) {
		t.Errorf("not announced yet: %v", err)
	}
	if err := Announce(dir, Instance{Port: 5, Token: "t"}); err != nil {
		t.Fatal(err)
	}
	if in, err := Running(dir); err != nil || in.Port != 5 {
		t.Errorf("%+v %v", in, err)
	}
	release() // as a crash would: its file stays
	if in, err := Running(dir); in != nil || err != nil {
		t.Errorf("a crashed one counts as running: %+v %v", in, err)
	}
}

func TestPrivate(t *testing.T) {
	t.Setenv(HomeEnv, filepath.Join(t.TempDir(), "a", "b"))
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(dir, "x.json", 1); err != nil {
		t.Fatal(err)
	}
	if os.PathSeparator == '\\' {
		return
	}
	for p, want := range map[string]os.FileMode{dir: 0o700, filepath.Join(dir, "x.json"): 0o600} {
		if st, _ := os.Stat(p); st.Mode().Perm() != want {
			t.Errorf("%s is %v", p, st.Mode())
		}
	}
}
