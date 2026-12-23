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
	// Someone who only looks whether a daemon is there holds the lock for a
	// moment, and one that is stopping for a little longer
	var release func()
	for end := time.Now().Add(2 * time.Second); ; time.Sleep(25 * time.Millisecond) {
		if release, err = state.Lock(dir); err == nil {
			break
		}
		if !errors.Is(err, state.ErrRunning) || time.Now().After(end) {
			return err
		}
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
