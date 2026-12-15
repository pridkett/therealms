package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestOperatorMCPCommandUsesOnlyTheSelectedWorld(t *testing.T) {
	const realm = "westgate"
	const childSocket = "REALMS_OPERATOR_MCP_TEST_SOCKET"
	if socket := os.Getenv(childSocket); socket != "" {
		if err := run(t.Context(), []string{"operator-mcp", "--socket", socket, "--world-id", realm}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var edits atomic.Int32
	socket := operatorMCPTestWorker(t, realm, &edits)
	if err := run(ctx, []string{"operator-mcp", "--socket", socket, "--world-id", "elsewhere"}); err == nil || !strings.Contains(err.Error(), "wrong world") {
		t.Fatalf("mismatched world launch = %v", err)
	}
	command := exec.Command(os.Args[0], "-test.run=^TestOperatorMCPCommandUsesOnlyTheSelectedWorld$")
	command.Env = append(os.Environ(), childSocket+"="+socket)
	command.Stderr = os.Stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "realm-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: command}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
		if tool.Annotations == nil || tool.Annotations.ReadOnlyHint != (!slices.Contains([]string{"operator_edit_character", "operator_edit_npc", "operator_set_npc_behavior", "operator_seed_rumor", "operator_edit_npc_memory", "operator_set_inference_policy", "operator_test_inference_provider"}, tool.Name)) {
			t.Errorf("unexpected annotations for %s: %+v", tool.Name, tool.Annotations)
		}
		var schema struct{ Properties map[string]json.RawMessage }
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"world_id", "owner_id", "player_id", "controller_grant"} {
			if _, exists := schema.Properties[key]; exists {
				t.Errorf("%s accepts identity selector %q", tool.Name, key)
			}
		}
		if tool.Name == "operator_edit_character" {
			for _, key := range []string{"ruler_id", "hero_id", "revision", "acknowledge_active", "name", "revive", "hp", "max_hp", "level",
				"class", "ancestry", "scores", "experience", "appearance", "weapon_id", "armor_id", "shield", "pack", "prepared", "company_gold"} {
				if _, exists := schema.Properties[key]; !exists {
					t.Errorf("operator edit is missing %q", key)
				}
			}
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"operator_edit_character", "operator_edit_npc", "operator_edit_npc_memory", "operator_get_inference_policy", "operator_get_inference_usage", "operator_get_npc_behavior", "operator_get_npc_decisions", "operator_get_npc_quests", "operator_get_npc_relationships", "operator_get_simulation_status", "operator_get_social_graph", "operator_inspect_character", "operator_inspect_npc", "operator_inspect_ruler", "operator_list_npc_correspondence", "operator_list_npc_goals", "operator_list_npc_memories", "operator_list_npcs", "operator_list_rulers", "operator_list_rumors", "operator_locate_npc", "operator_preview_npc_decision", "operator_seed_rumor", "operator_set_inference_policy", "operator_set_npc_behavior", "operator_test_inference_provider", "operator_trace_rumor"}) {
		t.Fatalf("operator MCP tools = %v", names)
	}
	var page world.OperatorPlayerPage
	callOperatorMCP(t, ctx, session, "operator_list_rulers", map[string]any{"search": "mara"}, &page)
	if len(page.Players) != 1 || page.Players[0].ID != "ruler" {
		t.Fatalf("ruler lookup = %+v", page)
	}
	var player world.OperatorPlayer
	callOperatorMCP(t, ctx, session, "operator_inspect_ruler", map[string]any{"ruler_id": "ruler"}, &player)
	if len(player.Heroes) != 1 || player.Heroes[0].ID != "hero" {
		t.Fatalf("ruler hero list = %+v", player)
	}
	var character struct {
		world.OperatorCharacter
		Warnings []string
	}
	callOperatorMCP(t, ctx, session, "operator_inspect_character", map[string]any{"ruler_id": "ruler", "hero_id": "hero"}, &character)
	if !character.Active || character.Revision != 9 || character.Hero.Name != "Mara" || len(character.Warnings) != 1 ||
		!strings.Contains(character.Warnings[0], "This player is active") {
		t.Fatalf("inspected warning or revision = %+v", character)
	}

	args := map[string]any{"ruler_id": "ruler", "hero_id": "hero", "revision": character.Revision, "name": "New name", "hp": 0, "shield": false, "pack": []any{}}
	reply, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "operator_edit_character", Arguments: args})
	if err != nil || !reply.IsError || len(reply.Content) != 1 {
		t.Fatalf("editing without acknowledging active player = %+v, %v", reply, err)
	}
	warning, ok := reply.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(warning.Text, "review active controller") {
		t.Fatalf("active-player warning was omitted: %+v", reply.Content)
	}
	args["acknowledge_active"], args["world_id"] = true, "elsewhere"
	reply, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "operator_edit_character", Arguments: args})
	if err == nil && !reply.IsError {
		t.Fatal("operator tool accepted an injected world")
	}
	if got := edits.Load(); got != 1 {
		t.Fatalf("unrecognized selector reached the worker, which saw %d edit calls", got)
	}
	delete(args, "world_id")
	callOperatorMCP(t, ctx, session, "operator_edit_character", args, &character)
	if character.Revision != 10 || character.Hero.Name != "New name" || character.Hero.HP != 0 || edits.Load() != 2 {
		t.Fatalf("committed edit = %+v, calls = %d", character, edits.Load())
	}
}

func operatorMCPTestWorker(t *testing.T, realm string, edits *atomic.Int32) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "rlm-mcp-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "worker.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	check := func(r *http.Request, params map[string]string) {
		t.Helper()
		for key, want := range params {
			if got := r.URL.Query().Get(key); got != want {
				t.Errorf("%s %s = %q, want %q", r.URL.Path, key, got, want)
			}
		}
	}
	write := func(w http.ResponseWriter, status int, value any) {
		w.WriteHeader(status)
		if err := json.NewEncoder(w).Encode(value); err != nil {
			t.Error(err)
		}
	}
	mux.HandleFunc("GET /v1/status", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("world_id") != realm {
			write(w, http.StatusNotFound, world.RemoteError{Code: "wrong_world", Message: "wrong world"})
			return
		}
		write(w, http.StatusOK, world.Status{WorldID: realm})
	})
	mux.HandleFunc("GET /v1/admin/players", func(w http.ResponseWriter, r *http.Request) {
		check(r, map[string]string{"world_id": realm, "search": "mara"})
		write(w, http.StatusOK, world.OperatorPlayerPage{Players: []world.OperatorPlayerSummary{{ID: "ruler", Name: "Mara"}}})
	})
	mux.HandleFunc("GET /v1/admin/player", func(w http.ResponseWriter, r *http.Request) {
		check(r, map[string]string{"world_id": realm, "ruler_id": "ruler"})
		write(w, http.StatusOK, world.OperatorPlayer{WorldID: realm, Heroes: []world.OperatorPlayerHero{{ID: "hero", Name: "Mara"}}})
	})
	ref := world.OperatorCharacterRef{WorldID: realm, RulerID: "ruler", HeroID: "hero"}
	initial := world.OperatorCharacter{OperatorCharacterRef: ref, Revision: 9, Active: true, Hero: founder.Hero{ID: "hero", Name: "Mara", HP: 6}}
	mux.HandleFunc("GET /v1/admin/character", func(w http.ResponseWriter, r *http.Request) {
		check(r, map[string]string{"world_id": realm, "ruler_id": "ruler", "hero_id": "hero"})
		write(w, http.StatusOK, initial)
	})
	mux.HandleFunc("POST /v1/admin/character", func(w http.ResponseWriter, r *http.Request) {
		edits.Add(1)
		var edit world.OperatorCharacterEdit
		if err := json.NewDecoder(r.Body).Decode(&edit); err != nil || edit.OperatorCharacterRef != ref || edit.Revision != 9 {
			t.Errorf("MCP did not send the selected character revision: %+v, %v", edit, err)
			write(w, http.StatusBadRequest, world.RemoteError{Code: "bad_edit", Message: "bad edit"})
			return
		}
		if !edit.AcknowledgeActive {
			write(w, http.StatusConflict, world.RemoteError{Code: "character_active", Message: "review active controller"})
			return
		}
		if edit.Name == nil || *edit.Name != "New name" || edit.HP == nil || *edit.HP != 0 ||
			edit.Shield == nil || *edit.Shield || edit.Pack == nil || len(*edit.Pack) != 0 {
			t.Errorf("MCP omitted a supplied patch field: %+v", edit)
			write(w, http.StatusBadRequest, world.RemoteError{Code: "bad_edit", Message: "bad edit"})
			return
		}
		updated := initial
		updated.Revision++
		updated.Hero.Name, updated.Hero.HP = *edit.Name, *edit.HP
		write(w, http.StatusOK, updated)
	})
	worker := &http.Server{Handler: mux}
	done := make(chan error, 1)
	go func() { done <- worker.Serve(listener) }()
	t.Cleanup(func() {
		_ = worker.Close()
		if err := <-done; err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	})
	return socket
}

func callOperatorMCP(t *testing.T, ctx context.Context, session *mcp.ClientSession, name string, args map[string]any, output any) {
	t.Helper()
	reply, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || reply.IsError {
		t.Fatalf("%s returned %+v, %v", name, reply, err)
	}
	raw, err := json.Marshal(reply.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, output); err != nil {
		t.Fatal(err)
	}
}
