package worker

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/doorgames-common/llm"
	"github.com/pridkett/therealms/world"
)

func TestProtocolSelectionThroughOperatorMCP(t *testing.T) {
	cfg := testConfig(t)
	var count atomic.Int32
	cfg.Inference = providerFixture(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		switch count.Add(1) {
		case 1:
			if r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer fixture-only" || body["store"] != false || body["max_output_tokens"] != float64(maxCompletion) {
				t.Error("unexpected Responses request")
			}
			fmt.Fprint(w, `{"output":[{"type":"message","content":[{"type":"output_text","text":"Welcome."}]}],"usage":{"input_tokens":31,"output_tokens":3}}`)
		case 2:
			if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "fixture-only" || r.Header.Get("Authorization") != "" || body["max_tokens"] != float64(maxCompletion) {
				t.Error("unexpected Messages request")
			}
			fmt.Fprint(w, `{"content":[{"type":"text","text":"A bright day for timber."}],"usage":{"input_tokens":23,"output_tokens":5}}`)
		default:
			t.Error("unexpected retry")
		}
	})
	cfg.Inference.defaults.Requests = 2
	c, stop, ctx := runTimedWorld(t, cfg)
	admin := connectRulerMCP(t, ctx, cfg.Socket, doormcp.Caller{BoardID: "board", PlayerID: 2, World: cfg.WorldID, Grant: "agent.admin", Admin: true})
	var v world.InferenceStatus
	callRulerMCP(t, ctx, admin, "operator_get_inference_policy", map[string]any{}, &v, false)
	if !slices.Equal(v.APIs, []llm.API{llm.ChatCompletions, llm.Responses, llm.Messages}) || v.Policy.API != llm.ChatCompletions {
		t.Fatal(v)
	}
	var policy map[string]any
	if err := json.Unmarshal(encodeFixture(t, v.Policy), &policy); err != nil {
		t.Fatal(err)
	}
	policy["api"] = "invalid"
	callRulerMCP(t, ctx, admin, "operator_set_inference_policy", policy, nil, true)
	policy["api"] = "responses"
	callRulerMCP(t, ctx, admin, "operator_set_inference_policy", policy, &v, false)
	callRulerMCP(t, ctx, admin, "operator_test_inference_provider", map[string]any{}, &v, false)
	if v.Result != "Connected" || v.Policy.API != llm.Responses || v.Usage.Input != 31 {
		t.Fatal(v)
	}
	policy["api"] = "messages"
	policy["revision"] = v.Policy.Revision
	callRulerMCP(t, ctx, admin, "operator_set_inference_policy", policy, &v, false)
	stop()
	c, _, ctx = runTimedWorld(t, cfg)
	scope := testSession(t, ctx, c, cfg.WorldID)
	d, err := c.Converse(ctx, world.ConversationOrder{Scope: scope, Conversation: world.Conversation{CommandID: "hello", NPC: sawyer, Action: "greet"}})
	if err != nil || !strings.Contains(d.Text, "bright day") {
		t.Fatal(d, err)
	}
	status, err := c.Inference(ctx, world.InferenceRequest{WorldID: cfg.WorldID, Test: true})
	if err != nil || status.Result != "Daily limit reached" || status.Usage.Input != 54 || status.Usage.Output != 8 || status.Policy.API != llm.Messages || count.Load() != 2 {
		t.Fatal(status, err)
	}
}

func TestVendorKeyScope(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "openai-fixture")
	t.Setenv("ANTHROPIC_API_KEY", "anthropic-fixture")
	for _, tc := range []struct{ provider, base, want string }{
		{"openai", "https://api.openai.com/v1", "openai-fixture"},
		{"anthropic", "https://api.anthropic.com/v1", "anthropic-fixture"},
		{"openai-compatible", "https://api.openai.com/v1", ""},
		{"openai", "https://api.openai.com.other/v1", ""},
		{"openai", "https://api.openai.com/v1/proxy", ""},
		{"anthropic", "https://api.openai.com/v1", ""},
		{"anthropic", "http://api.anthropic.com/v1", ""},
		{"proxy", "https://api.anthropic.com/v1", ""},
	} {
		if vendorKey(tc.provider, tc.base) != tc.want {
			t.Errorf("unexpected key selection for %s %s", tc.provider, tc.base)
		}
	}
}

func TestProtocolEnvironment(t *testing.T) {
	var calls atomic.Int32
	providerFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/messages" || r.Header.Get("Authorization") != "" {
			t.Error("incorrect Messages path or auth")
		}
		var want string
		switch calls.Add(1) {
		case 1:
			want = "fixture-only"
		case 2:
			want = "game-key"
		case 3:
			want = ""
		}
		if r.Header.Get("x-api-key") != want {
			t.Error("wrong credential source")
		}
		fmt.Fprint(w, `{"content":[{"type":"text","text":"A greeting."}]}`)
	})
	t.Setenv("REALMS_LLM_BASE_URL", strings.TrimSuffix(os.Getenv("REALMS_LLM_BASE_URL"), "/v1/"))
	t.Setenv("REALMS_LLM_PROVIDER", "anthropic")
	t.Setenv("REALMS_LLM_API", "")
	t.Setenv("REALMS_LLM_API_KEY", "game-key")
	t.Setenv("ANTHROPIC_API_KEY", "do-not-forward")
	for i := 0; i < 3; i++ {
		if i == 1 {
			t.Setenv("REALMS_LLM_API_KEY_FILE", "")
		}
		if i == 2 {
			t.Setenv("REALMS_LLM_API_KEY", "")
		}
		cfg := InferenceEnvironment()
		if cfg.client == nil || cfg.defaults.API != llm.Messages {
			t.Fatal("Messages default")
		}
		if _, err := cfg.client.Generate(t.Context(), llm.Request{API: cfg.defaults.API, Model: "test", Input: "Hello", MaxOutputTokens: 32}); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 3 {
		t.Fatal(calls.Load())
	}
	t.Setenv("REALMS_LLM_API", "responses")
	if InferenceEnvironment().client != nil {
		t.Fatal("accepted incompatible protocol")
	}
	t.Setenv("REALMS_LLM_PROVIDER", "proxy")
	if cfg := InferenceEnvironment(); cfg.client == nil || cfg.defaults.API != llm.Responses {
		t.Fatal("proxy protocol")
	}
	t.Setenv("REALMS_LLM_API", "")
	t.Setenv("REALMS_LLM_PROVIDER", "")
	if cfg := InferenceEnvironment(); cfg.client == nil || cfg.defaults.API != llm.ChatCompletions {
		t.Fatal("legacy settings")
	}
	t.Setenv("REALMS_LLM_API_KEY_FILE", t.TempDir()+"/not-present")
	if InferenceEnvironment().client != nil {
		t.Fatal("missing key file should disable the client")
	}
}
