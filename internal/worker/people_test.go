package worker

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/world"
)

func providerFixture(t *testing.T, handler http.HandlerFunc) *InferenceConfig {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	file := filepath.Join(t.TempDir(), "credential")
	if err := os.WriteFile(file, []byte("fixture-only\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"API": "chat-completions", "ENABLED": "true", "PROVIDER": "openai-compatible", "API_KEY_FILE": file, "MODEL": "story", "BASE_URL": server.URL + "/v1/", "DAILY_REQUESTS": "1", "TIMEOUT_SECONDS": "2", "MAX_CONCURRENT": "1", "DAILY_INPUT_TOKENS": "20000", "DAILY_OUTPUT_TOKENS": "500", "BACKGROUND": "false"} {
		t.Setenv("REALMS_LLM_"+k, v)
	}
	return InferenceEnvironment()
}

func TestNPCProviderBudgetReplayAndRestart(t *testing.T) {
	cfg := testConfig(t)
	var calls atomic.Int32
	cfg.Inference = providerFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer fixture-only" || !strings.Contains(string(b), "Blunt") || strings.Contains(string(b), "fixture-only") {
			t.Error("wrong request")
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"Good timber rings true."}}],"usage":{"prompt_tokens":100,"completion_tokens":8}}`)
	})
	c, stop, ctx := runTimedWorld(t, cfg)
	scope := testSession(t, ctx, c, cfg.WorldID)
	q := world.InferenceRequest{WorldID: cfg.WorldID}
	status, err := c.Inference(ctx, q)
	if err != nil || !status.Configured {
		t.Fatal(status, err)
	}
	b, _ := json.Marshal(status)
	if strings.Contains(string(b), "fixture-only") {
		t.Fatal("key in status")
	}
	req := world.ConversationOrder{Scope: scope, Conversation: world.Conversation{CommandID: "talk", NPC: sawyer, Action: "greet"}}
	d, err := c.Converse(ctx, req)
	if err != nil || !strings.Contains(d.Text, "Good timber") {
		t.Fatal(d, err)
	}
	if replay, err := c.Converse(ctx, req); err != nil || replay != d {
		t.Fatal(replay, err)
	}
	if err = c.EndSession(ctx, scope); err != nil {
		t.Fatal(err)
	}
	stop()
	c, _, ctx = runTimedWorld(t, cfg)
	req.Scope = testSession(t, ctx, c, cfg.WorldID)
	req.CommandID = "talk2"
	req.Revision = 1
	d, err = c.Converse(ctx, req)
	if err != nil || !strings.Contains(d.Text, "Back again") || calls.Load() != 1 {
		t.Fatal(d, err, calls.Load())
	}
	status, err = c.Inference(ctx, q)
	if err != nil || status.Usage.Requests != 1 || status.Usage.Generated != 1 || status.Usage.Input != 100 || status.Usage.Fallback != 1 {
		t.Fatal(status, err)
	}
	pol := status.Policy
	pol.Enabled = false
	q.Policy = &pol
	if _, err = c.Inference(ctx, q); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Inference(ctx, q); err == nil {
		t.Fatal("accepted a stale policy")
	}
}

func TestNPCContinuityAndRulerPrivacy(t *testing.T) {
	cfg := testConfig(t)
	_, _, ctx := runTimedWorld(t, cfg)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 92, World: cfg.WorldID, Grant: "play", Play: true}
	agent := connectRulerMCP(t, ctx, cfg.Socket, caller)
	var ruler world.Ruler
	callRulerMCP(t, ctx, agent, "create_player", map[string]any{"name": "Wren", "request_id": "create-wren"}, &ruler, false)
	var scope world.Scope
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &scope, false)
	var people world.People
	callRulerMCP(t, ctx, agent, "list_nearby_npcs", map[string]any{"session_id": scope.SessionID}, &people, false)
	if len(people.People) != 1 || people.People[0].ID != sawyer {
		t.Fatal(people)
	}
	args := map[string]any{"session_id": scope.SessionID, "npc_id": sawyer, "command_id": "talk", "expected_revision": 0, "action": "say", "message": "Look for blue chalk."}
	var d world.Decision
	callRulerMCP(t, ctx, agent, "conversation_act", args, &d, false)
	args["command_id"] = "stale"
	callRulerMCP(t, ctx, agent, "conversation_act", args, nil, true)
	args["npc_id"] = keeper
	callRulerMCP(t, ctx, agent, "conversation_act", args, nil, true)
	admin := connectRulerMCP(t, ctx, cfg.Socket, doormcp.Caller{BoardID: "board", PlayerID: 2, World: cfg.WorldID, Grant: "agent.admin", Admin: true})
	var v world.SocialView
	read := map[string]any{"npc_id": sawyer, "ruler_id": scope.RulerID}
	callRulerMCP(t, ctx, admin, "operator_get_npc_relationships", read, &v, false)
	if len(v.Bonds) != 1 || len(v.Bonds[0].Notes) != 1 || v.Bonds[0].Notes[0].Text != "Look for blue chalk." {
		t.Fatal(v)
	}
	edit := map[string]any{"npc_id": sawyer, "ruler_id": scope.RulerID, "revision": 1, "operation": "pin", "memory_id": v.Bonds[0].Notes[0].ID}
	callRulerMCP(t, ctx, admin, "operator_edit_npc_memory", edit, &v, false)
	if !v.Bonds[0].Notes[0].Pinned {
		t.Fatal(v)
	}
	callRulerMCP(t, ctx, admin, "operator_edit_npc_memory", edit, nil, true)
	callRulerMCP(t, ctx, agent, "end_session", map[string]any{"session_id": scope.SessionID}, nil, false)
	callRulerMCP(t, ctx, agent, "create_player", map[string]any{"name": "Teal", "request_id": "create-teal"}, &ruler, false)
	callRulerMCP(t, ctx, agent, "start_session", map[string]any{"ruler_id": ruler.ID}, &scope, false)
	var a world.Person
	callRulerMCP(t, ctx, agent, "get_conversation", map[string]any{"session_id": scope.SessionID, "npc_id": sawyer}, &a, false)
	if len(a.History) != 0 || a.Revision != 0 {
		t.Fatal(a)
	}
}

func TestNPCNewsAndPrivateLetter(t *testing.T) {
	ctx := t.Context()
	cfg := testConfig(t)
	clock := time.Date(2026, 12, 9, 23, 59, 58, 0, time.UTC)
	cfg.Now = func() time.Time { return clock }
	cfg.BoardZone = "UTC"
	cfg.BoardReset = "00:00"
	var calls atomic.Int32
	cfg.Inference = providerFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `{"choices":[{"message":{"content":"Count twice."}}]}`)
	})
	cfg.Inference.defaults.Background = true
	s, _, close, err := openRuntime(ctx, cfg, false)
	if err != nil {
		t.Fatal(err)
	}
	defer close()
	owner := world.OwnerRef{WorldID: s.worldID, OwnerID: world.BBSOwnerID("board", 12)}
	ruler, err := s.createRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: "west", Name: "West"})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := s.startSession(ctx, world.RulerRef{WorldID: s.worldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	seed, err := s.socialAdmin(ctx, world.SocialRequest{WorldID: s.worldID, Seed: &world.NewsSeed{NPC: keeper, Text: "the pears are ripe."}})
	if err != nil || len(seed.News) != 1 {
		t.Fatal(seed, err)
	}
	cfg.Inference.defaults.Enabled = false
	req := world.ConversationOrder{Scope: scope, Conversation: world.Conversation{NPC: sawyer, CommandID: "hello", Action: "greet"}}
	if _, err = s.converse(ctx, req); err != nil {
		t.Fatal(err)
	}
	req.Action = "write_letter"
	req.Message = "Can you spare a board?"
	req.Revision = 1
	req.CommandID = "letter"
	if _, err = s.converse(ctx, req); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 0 {
		t.Fatal("disabled provider called")
	}
	cfg.Inference.defaults.Enabled = true
	s.draftLetter(ctx)
	s.draftLetter(ctx)
	clock = clock.Add(4 * time.Second)
	if _, err = s.tick(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = s.tick(ctx); err != nil {
		t.Fatal(err)
	}
	v, err := s.people(ctx, scope)
	if err != nil || len(v.Rumors) != 0 || len(v.People) != 1 || v.People[0].Pending || calls.Load() != 1 {
		t.Fatal(v, err, calls.Load())
	}
	if d := v.People[0].History[2]; d.Action != "reply" || !strings.Contains(d.Text, "Count twice") {
		t.Fatal(d)
	}
	req.CommandID = "news"
	req.Action = "ask_rumors"
	req.Message = ""
	req.Revision = 3
	d, err := s.converse(ctx, req)
	if err != nil || !strings.Contains(d.Text, "pears") {
		t.Fatal(d, err)
	}
	v, err = s.people(ctx, scope)
	if err != nil || len(v.Rumors) != 1 || v.Rumors[0].From != "" {
		t.Fatal(v, err)
	}
	news, err := s.socialAdmin(ctx, world.SocialRequest{WorldID: s.worldID, SocialQuery: world.SocialQuery{Rumor: seed.News[0].ID}})
	if err != nil || len(news.News) != 2 || news.News[1].From != keeper && news.News[0].From != keeper {
		t.Fatal(news, err)
	}
	var count int
	if err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM realm_mail_notices WHERE kind='campaign'").Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}

func TestNPCProviderFailureAndRevision(t *testing.T) {
	cfg := testConfig(t)
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	cfg.Inference = providerFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			close(started)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			fmt.Fprint(w, `{"choices":[{"message":{"content":"A stale voice."}}]}`)
		case 2:
			fmt.Fprint(w, `{"choices":[{"message":{"content":"bad\u001b[31m"}}]}`)
		default:
			http.Error(w, "private provider details", 503)
		}
	})
	cfg.Inference.defaults.Requests = 5
	c, _, ctx := runTimedWorld(t, cfg)
	scope := testSession(t, ctx, c, cfg.WorldID)
	req := world.ConversationOrder{Scope: scope, Conversation: world.Conversation{NPC: sawyer, CommandID: "first", Action: "greet"}}
	result := make(chan error, 1)
	go func() {
		d, err := c.Converse(ctx, req)
		if err == nil && strings.Contains(d.Text, "stale") {
			err = fmt.Errorf("stale provider output reached player")
		}
		result <- err
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("no provider call")
	}
	q := world.SocialRequest{WorldID: cfg.WorldID, SocialQuery: world.SocialQuery{NPC: sawyer}}
	v, err := c.Social(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	q.Profile = &v.Profiles[0]
	q.Profile.Voice = "Courtly"
	if _, err = c.Social(ctx, q); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	for i := 1; i < 3; i++ {
		req.CommandID = fmt.Sprintf("step-%d", i)
		req.Revision = i
		d, err := c.Converse(ctx, req)
		if err != nil || strings.ContainsAny(d.Text, "\x1b") || strings.Contains(d.Text, "private") || !strings.Contains(d.Text, "Back again") {
			t.Fatal(d, err)
		}
	}
	q.Profile.Engine = "builtin"
	q.Profile.Revision++
	if _, err = c.Social(ctx, q); err != nil {
		t.Fatal(err)
	}
	req.CommandID = "builtin"
	req.Revision = 3
	if _, err = c.Converse(ctx, req); err != nil || calls.Load() != 3 {
		t.Fatal(err, calls.Load())
	}
}

func TestNPCPreviewUpgrade(t *testing.T) {
	ctx := t.Context()
	for n := 0; n <= 3; n++ {
		cfg := testConfig(t)
		db, err := sql.Open("sqlite", cfg.Database)
		if err != nil {
			t.Fatal(err)
		}
		old := slices.Clone(migrations[:46])
		if n == 0 {
			old = append(old, mapScaleMigration)
		} else {
			old = append(old, migrations[47:47+n]...)
		}
		for _, m := range old {
			if _, err = db.ExecContext(ctx, m); err != nil {
				t.Fatal(err)
			}
		}
		if _, err = db.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version=%d", len(old))); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			if _, err = db.ExecContext(ctx, "INSERT INTO world(id,installation) VALUES(?,1)", cfg.WorldID); err != nil {
				t.Fatal(err)
			}
			if _, err = db.ExecContext(ctx, "INSERT INTO npc_names VALUES(?,?,?,1)", cfg.WorldID, keeper, "Moss"); err != nil {
				t.Fatal(err)
			}
		}
		if err = db.Close(); err != nil {
			t.Fatal(err)
		}
		s, _, closeStore, err := openRuntime(ctx, cfg, false)
		if err != nil {
			t.Fatal(n, err)
		}
		list, err := s.operatorNPCs(ctx, world.NPCQuery{WorldID: cfg.WorldID, ID: keeper})
		if err != nil || n > 0 && list.NPCs[0].Name != "Moss" {
			t.Fatal(n, err, list)
		}
		closeStore()
	}
}
