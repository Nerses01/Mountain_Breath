//go:build unix

// Windows has no way to send SIGTERM to a process, so this file is compiled
// only where it can run: CI, and any Linux container.

package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"testing"
)

// The bug this pins: shutdownSignals listed only os.Interrupt, so the SIGTERM
// that `docker stop` sends killed the process with requests still inside.
// A real signal, sent to this very test process: if SIGTERM ever leaves the
// list again, the test binary itself dies here — which is the bug, exactly.
func TestSIGTERM_FinishesInFlightRequests(t *testing.T) {
	ctx, stop := signal.NotifyContext(context.Background(), shutdownSignals...)
	defer stop()
	assertDrains(t, ctx, func() {
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
	})
}
