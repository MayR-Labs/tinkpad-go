// Package app is Tinkpad as an app of its own on a Mac: a folder in
// Applications with a copy of this program, which shows the pads in a window
// instead of a browser tab. It is made on the person's own computer, so there
// is nothing to download and macOS has no reason to stop it.
package app

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/MayR-Labs/tinkpad-go/internal/utils"
)

const (
	// Name is what people see
	Name = "Tinkpad"
	// ID is what macOS knows the app by. It stays the same forever: the window
	// keeps its size and what the page saved by it.
	ID = "ng.mlabs.tinkpad"
)

// ErrOther means that this isn't a Mac
var ErrOther = errors.New("the Tinkpad app is only for Macs. Here, `tinkpad` opens it in your browser")

// Host is what the window needs from the rest of Tinkpad
type Host struct {
	// Link starts Tinkpad if it isn't running, and returns a link to it that
	// works once. first is true when the app was just opened.
	Link func(first bool) (string, error)
	// Running counts the pads that run code now
	Running func() int
	// Stop ends Tinkpad
	Stop func() error
}

// source says which program an app was copied from, and how that looked then
type source struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Time int64  `json:"time"`
}

func look(program string) (source, error) {
	st, err := os.Stat(program) // through links, such as Homebrew's
	if err != nil {
		return source{}, err
	}
	return source{program, st.Size(), st.ModTime().UnixNano()}, nil
}

func write(file string, b []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return utils.WriteFileAtomic(file, b, mode)
}
