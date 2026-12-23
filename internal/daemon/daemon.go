// Package daemon runs Tinkpad in the background, and talks to it.
//
// There is one per person. The first `tinkpad` starts it, later ones hand it
// their folder, and it lives on when the terminal closes, until `tinkpad stop`.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/MayR-Labs/tinkpad-go/internal/pads"
	"github.com/MayR-Labs/tinkpad-go/internal/server"
	"github.com/MayR-Labs/tinkpad-go/internal/state"
)

// Run is the daemon itself. It returns when it is asked to stop.
func Run(ctx context.Context, version string, port int) error {
	dir, err := state.Dir()
	if err != nil {
		return err
	}
	release, err := takeOver(dir)
	if err != nil {
		return err
	}
	defer release()
	state.Withdraw(dir) // what a crashed one left

	p, err := pads.Load(dir, os.Environ())
	if err != nil {
		return err
	}
	defer p.Close()
	s := server.New(p, version)
	if port == 0 {
		port = p.Settings().Port
	}
	if port == 0 {
		port = server.DefaultPort
	}
	if err := s.Listen(port); err != nil {
		return err
	}
	if err := state.Announce(dir, state.Instance{PID: os.Getpid(), Port: s.Port, Token: s.Token(), Version: version, Started: time.Now()}); err != nil {
		return err
	}
	defer state.Withdraw(dir)
	log.Printf("Tinkpad %s listens on port %d", version, s.Port)
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := s.Serve(ctx); err != nil {
		return fmt.Errorf("the server ended: %w", err)
	}
	log.Print("Tinkpad stopped")
	return nil
}

// takeOver takes the lock, or gives way to a daemon that has it.
//
// Someone who only looks whether a daemon is there holds the lock for a moment
// too, and may do so next to the file of a daemon that crashed. So this tries
// for a while, but gives way when a daemon turns out to be there to stay, and
// never takes the place of one that was told to stop meanwhile.
func takeOver(dir string) (release func(), err error) {
	there, seen := 0, false
	for end := time.Now().Add(2 * time.Second); ; time.Sleep(25 * time.Millisecond) {
		if release, err = state.Lock(dir); err == nil {
			if seen && !state.Announced(dir) { // it was alive, and took its file with it
				release()
				return nil, state.ErrRunning
			}
			return release, nil
		}
		if in, _ := state.Running(dir); in != nil {
			there, seen = there+1, true
		} else {
			there = 0
		}
		if !errors.Is(err, state.ErrRunning) || there == 4 || time.Now().After(end) {
			return nil, err
		}
	}
}
