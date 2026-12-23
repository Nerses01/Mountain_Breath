package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"
)

// The K8 case: refused at first, then let through.
func TestRetry_SucceedsAfterFailures(t *testing.T) {
	calls := 0
	failures, err := retry(context.Background(), time.Second, time.Millisecond, func(context.Context) error {
		calls++
		if calls < 3 {
			return errors.New("connection refused")
		}
		return nil
	})
	if err != nil || failures != 2 || calls != 3 {
		t.Errorf("got failures=%d err=%v after %d calls, want 2, nil, 3", failures, err, calls)
	}
}

// A database that never answers is still an error, and it is the try's own
// error: "connection refused" tells the reader of the log what happened,
// "context deadline exceeded" would not.
func TestRetry_GivesUpWithTheLastError(t *testing.T) {
	const within = 50 * time.Millisecond
	calls := 0
	start := time.Now()
	_, err := retry(context.Background(), within, 5*time.Millisecond, func(context.Context) error {
		calls++
		return fmt.Errorf("refused, try %d", calls)
	})
	elapsed := time.Since(start)

	if want := fmt.Sprintf("refused, try %d", calls); err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
	if elapsed < within || elapsed > within+time.Second {
		t.Errorf("gave up after %v, want just over %v", elapsed, within)
	}
}

// SIGTERM during the wait (a Job deleted, a node drained) ends it at once,
// not when the 15 s are over.
func TestRetry_StopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	start := time.Now()
	_, err := retry(ctx, time.Minute, 5*time.Millisecond, func(context.Context) error {
		return errors.New("connection refused")
	})
	if err == nil {
		t.Fatal("err = nil, want the last refusal")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("returned %v after the cancel, want at once", elapsed)
	}
}

// The real function against a real refusal: a port with nobody listening,
// the same answer k3s's policy gives. No database needed.
func TestWaitForDatabase_GivesUpOnAClosedPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close() // now nothing listens there, and connecting is refused

	const within = 300 * time.Millisecond
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	start := time.Now()
	err = waitForDatabase(context.Background(), logger, "postgres://mb@"+addr+"/mountain_breath?sslmode=disable", within)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("err = nil for a closed port")
	}
	if elapsed < within || elapsed > within+3*time.Second {
		t.Errorf("gave up after %v, want just over %v", elapsed, within)
	}
}
