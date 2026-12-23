// Package snippets keeps code worth having again as plain files: in a
// project's .tinkpad folder, where git can share them, or in the person's own.
package snippets

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Folder is where a project keeps its snippets
const Folder = ".tinkpad"

const (
	maxSize  = 1 << 20
	maxCount = 1000
	maxName  = 80
)

var (
	// ErrExists means there is a snippet with this name
	ErrExists = errors.New("there is a snippet with this name already")
	// ErrNotFound means the snippet is gone
	ErrNotFound = errors.New("that snippet isn't there any more")
)

// Snippet is one of them
type Snippet struct {
	File string    `json:"file"` // its name in the folder
	Name string    `json:"name"`
	Kind string    `json:"kind"`
	Code string    `json:"code"`
	At   time.Time `json:"at"`
}

// kinds are the endings that tell what a snippet is. The longer ones come
// first: .laravel.php is no plain PHP.
var kinds = []struct{ kind, end string }{
	{"laravel", ".laravel.php"}, {"django", ".django.py"}, {"regex", ".regex.json"},
	{"javascript", ".js"}, {"php", ".php"}, {"python", ".py"}, {"dart", ".dart"}, {"go", ".go"},
}

// open gives access to dir, which is folder inside base, and to nothing
// outside base: a link in a project somebody else made can't lead out of it.
func open(base, folder string) (*os.Root, error) {
	root, err := os.OpenRoot(base)
	if err != nil || folder == "" {
		return root, err
	}
	defer root.Close()
	return root.OpenRoot(folder)
}

// List reads the snippets in a folder of base, by name. A folder that isn't
// there has none.
func List(base, folder string) ([]Snippet, error) {
	out := []Snippet{}
	root, err := open(base, folder)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	files, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if s, ok := read(root, f.Name()); ok && len(out) < maxCount {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b Snippet) int {
		return strings.Compare(strings.ToLower(a.Name)+a.File, strings.ToLower(b.Name)+b.File)
	})
	return out, nil
}

func read(root *os.Root, file string) (Snippet, bool) {
	name, kind := split(file)
	if kind == "" {
		return Snippet{}, false
	}
	st, err := root.Stat(file)
	if err != nil || !st.Mode().IsRegular() || st.Size() > maxSize {
		return Snippet{}, false
	}
	b, err := root.ReadFile(file)
	if err != nil {
		return Snippet{}, false
	}
	code := strings.TrimPrefix(strings.ReplaceAll(string(b), "\r\n", "\n"), "\ufeff")
	if strings.HasSuffix(file, ".php") {
		code = strings.TrimPrefix(code, phpOpen)
	}
	return Snippet{File: file, Name: name, Kind: kind, Code: strings.TrimSuffix(code, "\n"), At: st.ModTime()}, true
}

// split reads a file's name. One that isn't a snippet has no kind.
func split(file string) (name, kind string) {
	if strings.HasPrefix(file, ".") {
		return "", ""
	}
	for _, k := range kinds {
		if name, ok := strings.CutSuffix(file, k.end); ok && name != "" {
			return name, k.kind
		}
	}
	return "", ""
}

// PHP files need this for editors and reviewers to read them as PHP. Pads
// don't, so it is taken off again.
const phpOpen = "<?php\n\n"

// Save writes a snippet and returns the name of its file. It makes the folder
// when it isn't there. Without replace, it leaves one with this name alone.
func Save(base, folder, name, kind, code string, replace bool) (string, error) {
	end := ""
	for _, k := range kinds {
		if k.kind == kind {
			end = k.end
		}
	}
	if end == "" {
		return "", errors.New("choose a language first")
	}
	if name = clean(name); name == "" {
		return "", errors.New("give the snippet a name")
	}
	if strings.TrimSpace(code) == "" {
		return "", errors.New("there is no code to save")
	}
	if len(code) > maxSize-len(phpOpen)-1 {
		return "", errors.New("that is too long for a snippet")
	}
	file := name + end
	if _, k := split(file); k != kind { // "users.laravel" saved as plain PHP
		return "", fmt.Errorf("a %s snippet can't have a name that ends like this", kind)
	}
	if strings.HasSuffix(end, ".php") && !strings.HasPrefix(strings.TrimSpace(code), "<?") {
		code = phpOpen + code
	}
	if !strings.HasSuffix(code, "\n") {
		code += "\n"
	}

	if folder != "" {
		root, err := os.OpenRoot(base)
		if err != nil {
			return "", err
		}
		err = root.Mkdir(folder, 0o755)
		root.Close()
		if err != nil && !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("can't make the folder %s: %w", folder, err)
		}
	} else if err := os.MkdirAll(base, 0o700); err != nil {
		return "", err
	}
	root, err := open(base, folder)
	if err != nil {
		return "", fmt.Errorf("can't open the folder for snippets: %w", err)
	}
	defer root.Close()
	mode := fs.FileMode(0o644)
	if folder == "" {
		mode = 0o600
	}
	if !replace {
		// Exclusive, so two at once can't both think the name is free
		f, err := root.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if errors.Is(err, fs.ErrExist) {
			return "", ErrExists
		}
		if err != nil {
			return "", err
		}
		_, err = f.WriteString(code)
		if err = errors.Join(err, f.Close()); err != nil {
			_ = root.Remove(file)
			return "", err
		}
		return file, nil
	}
	// Beside it and then in its place, so a full disk can't leave half of it
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	temp := "." + hex.EncodeToString(b) + ".tmp"
	err = root.WriteFile(temp, []byte(code), mode)
	if err == nil {
		err = root.Rename(temp, file)
	}
	if err != nil {
		_ = root.Remove(temp)
		return "", err
	}
	return file, nil
}

// Delete removes a snippet. It takes no other file.
func Delete(base, folder, file string) error {
	if _, kind := split(file); kind == "" || path.Base(file) != file || strings.ContainsAny(file, `/\`) {
		return ErrNotFound
	}
	root, err := open(base, folder)
	if err != nil {
		return ErrNotFound
	}
	defer root.Close()
	if err := root.Remove(file); errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	return nil
}

// clean makes a name every system can have a file by
func clean(name string) string {
	name = strings.Map(func(r rune) rune {
		switch {
		case strings.ContainsRune(`/\:*?"<>|`, r):
			return '-'
		case !unicode.IsPrint(r):
			return ' '
		}
		return r
	}, name)
	name = strings.TrimLeft(strings.Join(strings.Fields(name), " "), ".- ")
	if r := []rune(name); len(r) > maxName {
		name = string(r[:maxName])
	}
	name = strings.TrimRight(name, ". ")
	first, _, _ := strings.Cut(strings.ToUpper(name), ".")
	switch first { // Windows keeps these for itself
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		name = "_" + name
	}
	return name
}
