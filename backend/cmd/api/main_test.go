package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"
)

// assertDrains runs serve with one request in flight, calls askToStop, and
// checks the whole promise of a graceful shutdown: new connections are
// refused, the request already inside still gets its answer, and serve
// returns without an error (which main turns into exit code 0).
func assertDrains(t *testing.T, ctx context.Context, askToStop func()) {
	t.Helper()

	entered := make(chan struct{})
	release := make(chan struct{})
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
		_, _ = io.WriteString(w, "order placed")
	})}
	ln, err := net.Listen("tcp", "127.0.0.1:0") // port 0 = any free port
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()

	served := make(chan error, 1)
	go func() { served <- serve(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), srv, ln) }()

	type answer struct {
		body string
		err  error
	}
	answered := make(chan answer, 1)
	go func() {
		resp, err := http.Get("http://" + addr)
		if err != nil {
			answered <- answer{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		answered <- answer{string(body), err}
	}()

	<-entered
	askToStop()

	// Wait until the door is closed, so that the request below really does
	// finish DURING the shutdown and not before it began.
	deadline := time.Now().Add(5 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err != nil {
			break
		}
		_ = conn.Close()
		if time.Now().After(deadline) {
			t.Fatal("still accepting connections 5s after being asked to stop")
		}
		time.Sleep(5 * time.Millisecond)
	}

	close(release)
	if got := <-answered; got.err != nil || got.body != "order placed" {
		t.Errorf("in-flight request got (%q, %v), want its answer", got.body, got.err)
	}
	if err := <-served; err != nil {
		t.Errorf("serve returned %v, want nil", err)
	}
}

func TestServe_FinishesInFlightRequests(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	assertDrains(t, ctx, cancel)
}

// An init container whose command is misspelt must fail. Ignoring the word
// would start a server there, and the Pod would wait for it forever.
func TestCommand_UnknownVerbIsRefused(t *testing.T) {
	for _, verb := range []string{"migrat", "--migrate", "", "clean-up"} {
		if code := command([]string{verb}); code != 2 {
			t.Errorf("command(%q) = %d, want 2", verb, code)
		}
	}
}

// The verbs a scheduler starts are known: without a database they fail
// like a run that could not connect (1), not like a typo (2). What they do
// to the database is the store suite's (TestDeleteExpired, TestMigrate_*).
func TestCommand_ScheduledVerbsAreKnown(t *testing.T) {
	t.Setenv("MB_DATABASE_URL", "") // config.Load refuses before any connection
	for _, verb := range []string{"migrate", "cleanup"} {
		if code := command([]string{verb}); code != 1 {
			t.Errorf("command(%q) with no database = %d, want 1", verb, code)
		}
	}
}
