package worker

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/pridkett/doorgames-common/llm"
	"github.com/pridkett/therealms/world"
)

// Log only fields chosen by the worker. Never pass a prompt, response,
// transport error, endpoint, key path or command payload to the logger.
type inferenceSource struct {
	kind string
	npc  string
}

type inferenceEvent struct {
	level  slog.Level
	reason string
	status int
}

func classifyGeneration(err error) inferenceEvent {
	var httpErr *llm.HTTPError
	switch {
	case err == nil:
		return inferenceEvent{level: slog.LevelDebug, reason: "generated"}
	case errors.Is(err, context.Canceled):
		return inferenceEvent{level: slog.LevelDebug, reason: "canceled"}
	case errors.Is(err, context.DeadlineExceeded):
		return inferenceEvent{level: slog.LevelWarn, reason: "timeout"}
	case errors.Is(err, llm.ErrConnection):
		return inferenceEvent{level: slog.LevelWarn, reason: "connection_failed"}
	case errors.Is(err, llm.ErrResponse):
		return inferenceEvent{level: slog.LevelWarn, reason: "invalid_response"}
	case errors.Is(err, llm.ErrConfiguration), errors.Is(err, llm.ErrRequest):
		return inferenceEvent{level: slog.LevelError, reason: "invalid_configuration"}
	case errors.As(err, &httpErr):
		event := inferenceEvent{level: slog.LevelWarn, reason: "http_error", status: httpErr.StatusCode}
		switch httpErr.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusProxyAuthRequired:
			event.level, event.reason = slog.LevelError, "authentication_failed"
		case http.StatusTooManyRequests:
			event.reason = "rate_limited"
		case http.StatusRequestTimeout, http.StatusGatewayTimeout:
			event.reason = "timeout"
		case http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity:
			event.level, event.reason = slog.LevelError, "request_rejected"
		default:
			if httpErr.StatusCode >= 500 {
				event.reason = "provider_unavailable"
			}
		}
		return event
	default:
		return inferenceEvent{level: slog.LevelWarn, reason: "generation_failed"}
	}
}

type inferenceWindow struct {
	next     time.Time
	revision int64
	day      string
	skipped  int
}

// One limiter per world, shared across NPCs, letters and operator probes.
// Keys come from fixed event categories and HTTP codes, never player data.
type inferenceLogs struct {
	mu      sync.Mutex
	windows map[inferenceEvent]inferenceWindow
}

func (l *inferenceLogs) admit(e inferenceEvent, revision int64, day string, now time.Time) (int, bool) {
	if e.level == slog.LevelDebug {
		return 0, true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.windows == nil {
		l.windows = make(map[inferenceEvent]inferenceWindow)
	}
	w, seen := l.windows[e]
	same := seen && w.revision == revision && w.day == day
	if same && (e.reason == "daily_limit" || now.Before(w.next)) {
		w.skipped++
		l.windows[e] = w
		return 0, false
	}
	l.windows[e] = inferenceWindow{next: now.Add(time.Minute), revision: revision, day: day}
	if same {
		return w.skipped, true
	}
	return 0, true
}

func (s *store) logInference(ctx context.Context, p world.InferencePolicy, src inferenceSource, event inferenceEvent, day string, elapsed time.Duration) {
	if !slog.Default().Enabled(ctx, event.level) {
		return
	}
	skipped, ok := s.inferenceLogs.admit(event, p.Revision, day, time.Now())
	if !ok {
		return
	}
	provider := "unconfigured"
	if cfg := s.inference; cfg != nil && len(cfg.apis) > 0 {
		provider = cfg.provider
	}
	attrs := []slog.Attr{
		slog.String("world", s.worldID), slog.String("source", src.kind),
		slog.String("provider", provider), slog.String("reason", event.reason),
		slog.Int64("latency_ms", elapsed.Milliseconds()),
	}
	if src.npc != "" {
		attrs = append(attrs, slog.String("npc", src.npc))
	}
	if p.API.Valid() {
		attrs = append(attrs, slog.String("api", string(p.API)))
	}
	if p.Model != "" && displayText(p.Model, 120) {
		attrs = append(attrs, slog.String("model", p.Model))
	}
	if event.status != 0 {
		attrs = append(attrs, slog.Int("http_status", event.status))
	}
	if day != "" {
		attrs = append(attrs, slog.String("board_day", day))
	}
	if skipped > 0 {
		attrs = append(attrs, slog.Int("suppressed", skipped))
	}
	slog.LogAttrs(ctx, event.level, "NPC inference", attrs...)
}

// Worker startup is the first point where both environment and saved
// per-world settings are known. An unconfigured offline game is normal.
func (s *store) checkInference(ctx context.Context) {
	cfg := s.inference
	if cfg == nil {
		return
	}
	p := cfg.defaults
	reason := cfg.problem
	if reason == "invalid_provider" || reason == "invalid_api" || reason == "invalid_policy" {
		// The offline defaults are not the configuration that failed.
		p = world.InferencePolicy{}
	}
	if reason == "" {
		tx, err := s.db.BeginTx(ctx, nil)
		if err == nil {
			p, err = s.policy(ctx, tx)
			tx.Rollback()
		}
		switch {
		case err != nil:
			reason = "policy_read_failed"
		case !p.Enabled:
			return
		case cfg.client == nil:
			reason = "missing_endpoint"
		case !slices.Contains(cfg.apis, p.API) || !validPolicy(p):
			reason = "invalid_policy"
		default:
			return
		}
	}
	s.logInference(ctx, p, inferenceSource{kind: "startup"}, inferenceEvent{level: slog.LevelError, reason: reason}, "", 0)
}
