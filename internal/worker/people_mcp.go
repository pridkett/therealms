package worker

import (
	"context"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/world"
	"slices"
)

func (s *store) registerPeople(server *doormcp.Server) {
	for tool, desc := range map[string]string{
		"list_nearby_npcs":        "Find people you can talk to here. Use get_conversation before acting.",
		"list_commitments":        "Show outstanding promises to known people.",
		"list_known_rumors":       "Read stories this ruler has heard.",
		"list_npc_correspondence": "List contacts with letters and replies.",
	} {
		doormcp.AddTool(server, tool, desc, false, func(ctx context.Context, c doormcp.Caller, in mcpSessionInput) (world.People, error) {
			v, err := s.people(ctx, mcpScope(c, in.Session))
			if err != nil {
				return world.People{}, mcpGameError(err)
			}
			if tool == "list_known_rumors" {
				return world.People{Rumors: v.Rumors}, nil
			}
			v.Rumors = nil
			v.People = slices.DeleteFunc(v.People, func(p world.Person) bool {
				switch tool {
				case "list_commitments":
					return p.Promise == ""
				case "list_npc_correspondence":
					return !p.Pending && !slices.ContainsFunc(p.History, letter)
				default:
					return !p.Nearby
				}
			})
			for i := range v.People {
				if tool == "list_npc_correspondence" {
					v.People[i].History = slices.DeleteFunc(v.People[i].History, func(d world.Decision) bool { return !letter(d) })
				} else {
					v.People[i].History = nil
				}
			}
			return v, nil
		})
	}
	for tool, desc := range map[string]string{
		"get_conversation":     "Read this ruler's conversation and available actions. Use its revision as expected_revision.",
		"get_npc_relationship": "Read this contact's apparent disposition, commitments and location.",
		"get_npc_quests":       "Read a known contact's quest associations.",
	} {
		doormcp.AddTool(server, tool, desc, false, func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			ID string `json:"npc_id"`
		}) (world.Person, error) {
			v, err := s.people(ctx, mcpScope(c, in.Session))
			if err != nil {
				return world.Person{}, mcpGameError(err)
			}
			for _, p := range v.People {
				if p.ID == in.ID {
					if tool != "get_conversation" {
						p.Actions = nil
						p.History = nil
					}
					if tool == "get_npc_quests" {
						p.Promise = ""
						p.Disposition = ""
					}
					return p, nil
				}
			}
			return world.Person{}, doormcp.Refuse("Unknown contact.")
		})
	}
	doormcp.AddTool(server, "conversation_act", "Use one available action from get_conversation. Include message only with say or write_letter. Reuse command_id for retries.", true,
		func(ctx context.Context, c doormcp.Caller, in struct {
			mcpSessionInput
			world.Conversation
		}) (world.Decision, error) {
			d, err := s.converse(ctx, world.ConversationOrder{Scope: mcpScope(c, in.Session), Conversation: in.Conversation})
			return d, mcpGameError(err)
		})
}
func letter(d world.Decision) bool {
	return slices.Contains([]string{"write_letter", "reply", "reminder", "warning", "thanks"}, d.Action)
}

func (t operatorTools) registerIntelligence(server *mcp.Server, id string) {
	for name, desc := range map[string]string{
		"operator_get_inference_policy":    "Inspect effective provider, non-secret settings and revision.",
		"operator_get_inference_usage":     "Report requests, tokens and fallbacks today.",
		"operator_test_inference_provider": "Spend one budgeted request testing the installed provider, even if dialogue is off.",
	} {
		mcp.AddTool(server, operatorMCPTool(name, desc, name != "operator_test_inference_provider"), func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, world.InferenceStatus, error) {
			v, err := t.inference(ctx, world.InferenceRequest{WorldID: id, Test: name == "operator_test_inference_provider"})
			return nil, v, operatorToolError(err)
		})
	}
	mcp.AddTool(server, operatorMCPTool("operator_set_inference_policy", "Replace the complete policy using the current revision and an api from available_apis. The destination and credentials belong to the worker.", false), func(ctx context.Context, _ *mcp.CallToolRequest, p world.InferencePolicy) (*mcp.CallToolResult, world.InferenceStatus, error) {
		v, err := t.inference(ctx, world.InferenceRequest{WorldID: id, Policy: &p})
		return nil, v, operatorToolError(err)
	})
	mcp.AddTool(server, operatorMCPTool("operator_set_npc_behavior", "Save an inspected profile with its revision. Use scores from 0 through 100.", false), func(ctx context.Context, _ *mcp.CallToolRequest, p world.Persona) (*mcp.CallToolResult, world.SocialView, error) {
		v, err := t.social(ctx, world.SocialRequest{WorldID: id, Profile: &p})
		return nil, v, operatorToolError(err)
	})
	mcp.AddTool(server, operatorMCPTool("operator_seed_rumor", "Give one public story to one NPC. Use trace_rumor to follow it.", false), func(ctx context.Context, _ *mcp.CallToolRequest, p world.NewsSeed) (*mcp.CallToolResult, world.SocialView, error) {
		v, err := t.social(ctx, world.SocialRequest{WorldID: id, Seed: &p})
		return nil, v, operatorToolError(err)
	})
	mcp.AddTool(server, operatorMCPTool("operator_edit_npc_memory", "Edit working memory or relationship using revision from get_npc_relationships. Does not rewrite receipts.", false), func(ctx context.Context, _ *mcp.CallToolRequest, p world.MemoryChange) (*mcp.CallToolResult, world.SocialView, error) {
		v, err := t.social(ctx, world.SocialRequest{WorldID: id, Change: &p})
		return nil, v, operatorToolError(err)
	})
	for name, desc := range map[string]string{
		"operator_get_npc_behavior":        "Read complete behavior profiles and revisions.",
		"operator_list_npc_goals":          "Read current goals and autonomy.",
		"operator_get_social_graph":        "Read friendship links, sociability and discretion.",
		"operator_get_npc_relationships":   "Inspect ruler relationships, memory IDs and revisions.",
		"operator_get_npc_decisions":       "Inspect recent decisions and reasons.",
		"operator_list_npc_correspondence": "Read pending letters and recent correspondence.",
		"operator_preview_npc_decision":    "Preview a board day decision for npc_id and ruler_id without running inference.",
		"operator_list_rumors":             "List recent public stories and sources.",
		"operator_trace_rumor":             "Trace the path of one rumor_id.",
		"operator_get_simulation_status":   "Inspect autonomous profiles, outstanding commitments and pending work.",
	} {
		mcp.AddTool(server, operatorMCPTool(name, desc, true), func(ctx context.Context, _ *mcp.CallToolRequest, q world.SocialQuery) (*mcp.CallToolResult, world.SocialView, error) {
			if (name == "operator_trace_rumor" && q.Rumor == "") || (name == "operator_preview_npc_decision" && (q.NPC == "" || q.Ruler == "")) {
				return nil, world.SocialView{}, errInput
			}
			v, err := t.social(ctx, world.SocialRequest{WorldID: id, SocialQuery: q})
			if err != nil {
				return nil, world.SocialView{}, operatorToolError(err)
			}
			var out world.SocialView
			switch name {
			case "operator_list_rumors", "operator_trace_rumor":
				out.News = v.News
			case "operator_preview_npc_decision":
				out.Preview = v.Preview
			case "operator_get_npc_behavior", "operator_list_npc_goals", "operator_get_social_graph":
				out.Profiles = v.Profiles
			default:
				if name == "operator_get_simulation_status" {
					out.Profiles = v.Profiles
				}
				for _, b := range v.Bonds {
					if name != "operator_get_npc_relationships" {
						b.Notes = nil
					}
					if name == "operator_list_npc_correspondence" {
						b.History = slices.DeleteFunc(b.History, func(d world.Decision) bool { return !letter(d) })
						if b.Pending == "" && len(b.History) == 0 {
							continue
						}
					}
					if name == "operator_get_simulation_status" {
						b.History = nil
						if b.Pending == "" && b.Promise == "" {
							continue
						}
					}
					out.Bonds = append(out.Bonds, b)
				}
			}
			return nil, out, nil
		})
	}
	for _, name := range []string{"operator_get_npc_quests", "operator_locate_npc"} {
		mcp.AddTool(server, operatorMCPTool(name, "Inspect NPC posts, live instances and associated quests. Omit npc_id for the roster.", true), func(ctx context.Context, _ *mcp.CallToolRequest, q struct {
			ID string `json:"npc_id,omitempty"`
		}) (*mcp.CallToolResult, world.NPCList, error) {
			v, err := t.npcs(ctx, world.NPCQuery{WorldID: id, ID: q.ID})
			return nil, v, operatorToolError(err)
		})
	}
}
