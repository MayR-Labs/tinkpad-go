// Package state is Tinkpad's folder in the user's config directory: the lock
// that keeps it to one instance, how to reach that instance, and saved data.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/MayR-Labs/tinkpad-go/internal/utils"
)

// HomeEnv moves the folder, for tests and for running two sets of pads
const HomeEnv = "TINKPAD_HOME"

// Dir is the folder, made when it is missing. Only its owner can read it: the
// pads may hold anything.
func Dir() (string, error) {
	dir := os.Getenv(HomeEnv)
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return "", fmt.Errorf("can't find your config folder (set %s to choose one): %w", HomeEnv, err)
		}
		dir = filepath.Join(base, "tinkpad")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("can't make %s: %w", dir, err)
	}
	return dir, nil
}

// Instance says how to reach the running daemon
type Instance struct {
	PID     int       `json:"pid"`
	Port    int       `json:"port"`
	Token   string    `json:"token"`
	Version string    `json:"version"`
	Started time.Time `json:"started"`
}

const (
	instanceFile = "daemon.json"
	lockFile     = "daemon.lock"
	// LogFile is where the daemon writes problems
	LogFile = "daemon.log"
)

// ErrRunning means another daemon holds the lock
var ErrRunning = errors.New("Tinkpad is already running")

// Lock takes the single place there is for a daemon. The system lets go of it
// when the process ends, however it ends.
func Lock(dir string) (release func(), err error) {
	f, err := os.OpenFile(filepath.Join(dir, lockFile), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lock(f); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}

// Running reads how to reach the daemon, or returns nil when none is running.
// A file left by one that crashed doesn't count, so nothing is ever sent to
// another program that has taken its port since.
func Running(dir string) (*Instance, error) {
	release, err := Lock(dir)
	if err == nil {
		release()
		return nil, nil
	}
	if !errors.Is(err, ErrRunning) {
		return nil, err
	}
	var in Instance
	if err := Load(dir, instanceFile, &in); err != nil || in.Port == 0 {
		return nil, ErrStarting
	}
	return &in, nil
}

// ErrStarting means a daemon is there but doesn't answer yet
var ErrStarting = errors.New("Tinkpad is still starting")

// Announce says how to reach this daemon; the caller holds the lock
func Announce(dir string, in Instance) error { return Save(dir, instanceFile, in) }

// Announced tells whether a daemon's file is there, be it running or crashed
func Announced(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, instanceFile))
	return err == nil
}

// Withdraw takes that back
func Withdraw(dir string) { _ = os.Remove(filepath.Join(dir, instanceFile)) }

// Load reads a JSON file of the folder. A missing one leaves v as it is.
func Load(dir, name string, v any) error {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s can't be read: %w", name, err)
	}
	return nil
}

// Save writes a JSON file of the folder
func Save(dir, name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return utils.WriteFileAtomic(filepath.Join(dir, name), b, 0o600)
}
