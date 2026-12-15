package worker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pridkett/bbs-common/doorlog"
	"github.com/pridkett/doorgames-common/llm"
	"github.com/pridkett/therealms/world"
)

// Use the same writer and parser as the supervised door.
func captureInference(t *testing.T) func() []doorlog.Record {
	t.Helper()
	file := filepath.Join(t.TempDir(), "worker.jsonl")
	logger, writer := doorlog.OpenWriter(doorlog.Options{Level: slog.LevelDebug, Fallback: file, Getenv: func(string) string { return "" }})
	if writer == nil {
		t.Fatal("missing log writer")
	}
	old := slog.Default()
	slog.SetDefault(logger)
	t.Cleanup(func() { slog.SetDefault(old); writer.Close() })
	return func() []doorlog.Record {
		t.Helper()
		if !writer.Flush(time.Second) {
			t.Fatal("log flush timed out")
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"fixture-only", "PRIVATE", "127.0.0.1", "untrusted_message", "Be brief", "Write a single brief"} {
			if bytes.Contains(raw, []byte(secret)) {
				t.Fatal("sensitive content appeared in logs")
			}
		}
		var records []doorlog.Record
		for _, line := range bytes.Split(raw, []byte("\n")) {
			if r, ok := doorlog.ParseLine(line, slog.LevelInfo); ok && r.Message == "NPC inference" {
				records = append(records, r)
			}
		}
		return records
	}
}

func TestInferenceDoorLog(t *testing.T) {
	records := captureInference(t)
	ctx := t.Context()
	cfg := testConfig(t)
	var calls atomic.Int32
	cfg.Inference = providerFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1, 2:
			http.Error(w, "PRIVATE provider body", 503)
		case 3:
			http.Error(w, "PRIVATE auth", 401)
		case 4:
			http.Error(w, "PRIVATE throttle", 429)
		case 5:
			fmt.Fprint(w, "PRIVATE malformed JSON")
		case 6:
			fmt.Fprint(w, `{"choices":[{"message":{"content":"PRIVATE generated reply"}}]}`)
		case 7:
			fmt.Fprint(w, `{"choices":[{"message":{"content":"PRIVATE\u001b"}}]}`)
		default:
			t.Error("unexpected request")
		}
	})
	cfg.Inference.defaults.Requests = 7
	cfg.Inference.defaults.Output = 7 * maxCompletion
	cfg.Inference.defaults.Background = true
	s, _, closeStore, err := openRuntime(ctx, cfg, false)
	if err != nil {
		t.Fatal(err)
	}
	defer closeStore()
	owner := world.OwnerRef{WorldID: s.worldID, OwnerID: world.BBSOwnerID("board", 12)}
	ruler, err := s.createRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: "west", Name: "West"})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := s.startSession(ctx, world.RulerRef{WorldID: s.worldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	req := world.ConversationOrder{Scope: scope, Conversation: world.Conversation{NPC: sawyer, Action: "say", Message: "PRIVATE memory"}}
	for i := 0; i < 3; i++ {
		req.Revision = i
		req.CommandID = fmt.Sprintf("talk-%d", i)
		if i == 2 {
			req.Action = "write_letter"
			req.Message = "PRIVATE letter"
		}
		d, err := s.converse(ctx, req)
		if err != nil || d.Text == "" || strings.Contains(d.Text, "provider body") {
			t.Fatal("missing offline response", err)
		}
	}
	s.draftLetter(ctx)
	for _, want := range []string{"provider returned HTTP 429", "invalid provider response", "Connected", "Unusable response", "Daily limit reached", "Daily limit reached"} {
		status, err := s.inferenceAdmin(ctx, world.InferenceRequest{WorldID: s.worldID, Test: true})
		if err != nil || status.Result != want {
			t.Fatalf("wanted %q, got %q, %v", want, status.Result, err)
		}
	}
	if calls.Load() != 7 {
		t.Fatal(calls.Load())
	}
	got := records()
	want := []struct {
		level                  slog.Level
		source, reason, status string
	}{
		{slog.LevelWarn, "dialogue", "provider_unavailable", "503"},
		{slog.LevelError, "letter", "authentication_failed", "401"},
		{slog.LevelWarn, "test", "rate_limited", "429"},
		{slog.LevelWarn, "test", "invalid_response", ""},
		{slog.LevelDebug, "test", "generated", ""},
		{slog.LevelWarn, "test", "unusable_response", ""},
		{slog.LevelInfo, "test", "daily_limit", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d records, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		a := got[i].Attrs
		if got[i].Level != w.level || a["reason"] != w.reason || a["source"] != w.source || a["world"] != cfg.WorldID || a["provider"] != "openai-compatible" || a["api"] != "chat-completions" || a["model"] != "story" || a["latency_ms"] == nil || a["board_day"] == nil {
			t.Errorf("unexpected record %+v", got[i])
		}
		if w.status != "" && fmt.Sprint(a["http_status"]) != w.status {
			t.Error(a)
		}
		if w.source != "test" && a["npc"] != sawyer {
			t.Error(a)
		}
	}
}

func TestInferenceStartupLog(t *testing.T) {
	records := captureInference(t)
	providerFixture(t, func(w http.ResponseWriter, r *http.Request) { t.Error("startup must not send requests") })
	t.Setenv("REALMS_LLM_API_KEY_FILE", "")
	t.Setenv("REALMS_LLM_API_KEY", "")
	t.Setenv("REALMS_LLM_ENABLED", "false")
	t.Setenv("REALMS_LLM_BASE_URL", "")
	cfg := testConfig(t)
	start := func() {
		cfg.Inference = InferenceEnvironment()
		_, _, closeStore, err := openRuntime(t.Context(), cfg, false)
		if err != nil {
			t.Fatal(err)
		}
		closeStore()
	}
	start()
	if len(records()) != 0 {
		t.Fatal("offline startup produced an error")
	}
	t.Setenv("REALMS_LLM_ENABLED", "true")
	start()
	t.Setenv("REALMS_LLM_BASE_URL", "https://user:PRIVATE@proxy.invalid")
	start()
	t.Setenv("REALMS_LLM_API_KEY_FILE", filepath.Join(t.TempDir(), "PRIVATE"))
	start()
	t.Setenv("REALMS_LLM_PROVIDER", "PRIVATE")
	start()
	got := records()
	want := []string{"missing_endpoint", "invalid_endpoint_or_key", "invalid_key_file", "invalid_provider"}
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for i, r := range got {
		if r.Level != slog.LevelError || r.Attrs["reason"] != want[i] || r.Attrs["source"] != "startup" || r.Attrs["world"] != cfg.WorldID {
			t.Error(r)
		}
	}
}

func TestInferenceSuppression(t *testing.T) {
	var logs inferenceLogs
	now := time.Now()
	event := classifyGeneration(&llm.HTTPError{StatusCode: 503})
	day := "2026-12-15"
	var count atomic.Int32
	var group sync.WaitGroup
	for range 50 {
		group.Go(func() {
			if _, ok := logs.admit(event, 0, day, now); ok {
				count.Add(1)
			}
		})
	}
	group.Wait()
	if count.Load() != 1 {
		t.Fatal(count.Load())
	}
	if n, ok := logs.admit(event, 0, day, now.Add(time.Minute)); !ok || n != 49 {
		t.Fatal(n, ok)
	}
	if _, ok := logs.admit(event, 1, day, now.Add(time.Minute)); !ok {
		t.Fatal("policy change suppressed")
	}
	daily := inferenceEvent{level: slog.LevelInfo, reason: "daily_limit"}
	logs.admit(daily, 1, day, now)
	if _, ok := logs.admit(daily, 1, day, now.Add(time.Hour)); ok {
		t.Fatal("repeated board-day limit")
	}
	if _, ok := logs.admit(daily, 1, "2026-12-16", now.Add(time.Hour)); !ok {
		t.Fatal("new board day suppressed")
	}
}

func TestInferenceFailureClassification(t *testing.T) {
	for _, tc := range []struct {
		err    error
		level  slog.Level
		reason string
	}{
		{context.DeadlineExceeded, slog.LevelWarn, "timeout"},
		{context.Canceled, slog.LevelDebug, "canceled"},
		{llm.ErrConnection, slog.LevelWarn, "connection_failed"},
		{llm.ErrRequest, slog.LevelError, "invalid_configuration"},
		{&llm.HTTPError{StatusCode: 403}, slog.LevelError, "authentication_failed"},
		{&llm.HTTPError{StatusCode: 504}, slog.LevelWarn, "timeout"},
		{errors.New("PRIVATE"), slog.LevelWarn, "generation_failed"},
	} {
		if e := classifyGeneration(tc.err); e.level != tc.level || e.reason != tc.reason {
			t.Error(e)
		}
	}
}
