package api

import (
	"context"
	"net/http"
	"time"
)

type healthResponse struct {
	Status string `json:"status"`
}

// handleLive answers "is this process stuck?". Getting any answer at all is
// the answer, so it checks nothing. It must never check the database: the
// reaction to a failed liveness probe is to KILL the process, and restarting
// a healthy API does not repair a database — it only adds a second outage.
func (s *Server) handleLive(w http.ResponseWriter, r *http.Request) {
	s.respondJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

// readyTimeout bounds the question to the database. A frozen Postgres does
// not refuse, it just never answers, and a probe that hangs tells nobody
// anything. Keep it below the prober's own timeout.
const readyTimeout = time.Second

// handleReady answers "can this process serve customers right now?". The
// reaction to a no is gentle and reversible: send no traffic here, ask again
// shortly. That is why the database belongs in this probe and not in the
// other one.
func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		// The reason goes to the log, not to whoever asked: a driver error
		// names hosts and users.
		s.log.Warn("not ready", "error", err)
		s.respondError(w, http.StatusServiceUnavailable, "not_ready", "the database is not answering")
		return
	}
	s.respondJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

// handleSlow pretends to work for 5 seconds, but gives up early if the
// client disconnects (their request context is cancelled).
func (s *Server) handleSlow(w http.ResponseWriter, r *http.Request) {
	select {
	case <-time.After(5 * time.Second):
		s.respondJSON(w, http.StatusOK, map[string]string{"status": "finished slow work"})
	case <-r.Context().Done():
		s.log.Info("slow request abandoned by client", "reason", r.Context().Err())
	}
}
