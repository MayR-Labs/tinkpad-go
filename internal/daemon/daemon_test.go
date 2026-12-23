package daemon

import (
	"errors"
	"testing"
	"time"

	"github.com/MayR-Labs/tinkpad-go/internal/state"
)

func TestTakeOver(t *testing.T) {
	// hold is another process with the lock, for as long as it takes
	for _, c := range []struct {
		name      string
		announced bool
		hold      time.Duration
		withdraws bool
		want      error
	}{
		{"nobody is there", false, 0, false, nil},
		{"a crashed one left its file", true, 0, false, nil},
		{"someone only looks", false, 60 * time.Millisecond, false, nil},
		{"someone only looks, next to a crashed one's file", true, 40 * time.Millisecond, false, nil},
		{"one is there to stay", true, time.Second, false, state.ErrRunning},
		{"one is told to stop meanwhile", true, 40 * time.Millisecond, true, state.ErrRunning},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if c.announced {
				if err := state.Announce(dir, state.Instance{PID: 1, Port: 1}); err != nil {
					t.Fatal(err)
				}
			}
			let := make(chan struct{})
			if c.hold == 0 {
				close(let)
			} else {
				release, err := state.Lock(dir)
				if err != nil {
					t.Fatal(err)
				}
				time.AfterFunc(c.hold, func() {
					if c.withdraws {
						state.Withdraw(dir)
					}
					release()
					close(let)
				})
			}
			release, err := takeOver(dir)
			if !errors.Is(err, c.want) {
				t.Errorf("got %v, want %v", err, c.want)
			}
			if err == nil {
				release()
			}
			<-let
		})
	}
}
