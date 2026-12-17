# The people of the March

Open **Realm → People of the March** in the adventure hub. Meet Sawyer
Edda in your home town. Greet her, ask about work and return on another
day. Visit the Drowned Orchard to meet the keeper and the pruning crews.
Their questions, reputations, letters and rumors work offline.

## Connect a provider

No provider or key is required for offline play. To enable generated
dialogue, set these variables in the process that starts
`therealms serve`, or in the Afterbaud service supervising the worker.
Replace the example model ID with one your endpoint serves.

```sh
export REALMS_LLM_PROVIDER=openai-compatible
export REALMS_LLM_API=chat-completions
export REALMS_LLM_BASE_URL=http://127.0.0.1:11434/v1
export REALMS_LLM_MODEL=your-installed-model
export REALMS_LLM_ENABLED=true
export REALMS_LLM_DAILY_REQUESTS=25
export REALMS_LLM_DAILY_INPUT_TOKENS=50000
export REALMS_LLM_DAILY_OUTPUT_TOKENS=2500
export REALMS_LLM_TIMEOUT_SECONDS=5
export REALMS_LLM_MAX_CONCURRENT=2
export REALMS_LLM_BACKGROUND=false
./therealms serve --world-id westgate --db ./westgate/world.sqlite --socket ./westgate/run/worker.sock
```

Use an address reachable from the worker. The base URL is the exact
prefix, including `/v1` only when the service expects it. A proxy with
`REALMS_LLM_BASE_URL=https://proxy.example.org` and
`REALMS_LLM_API=responses` receives `POST /responses`.

| `REALMS_LLM_API` | Path appended to base URL | Authentication when configured |
| --- | --- | --- |
| `chat-completions` | `/chat/completions` | Bearer |
| `responses` | `/responses` | Bearer |
| `messages` | `/messages` | x-api-key and anthropic-version 2023-06-01 |

Choose `REALMS_LLM_PROVIDER` separately. For proxies, `openai-compatible`
(the default) uses legacy `max_tokens` for Chat Completions and `proxy`
uses `max_completion_tokens`. Both support all three protocols and
default to Chat Completions. Use a dedicated `REALMS_LLM_API_KEY` or
`REALMS_LLM_API_KEY_FILE` for an authenticated proxy. The file takes
precedence. A missing or empty configured file disables the client.

Direct vendor credentials are optional fallbacks only for the following
explicit provider and base URL pairs. With any other URL the worker never
uses a standard vendor key. A Realms-specific key overrides the fallback.

| Provider | Base URL | Supported APIs, default first | Fallback key |
| --- | --- | --- | --- |
| `openai` | `https://api.openai.com/v1` | `chat-completions`, `responses` | `OPENAI_API_KEY` |
| `anthropic` | `https://api.anthropic.com/v1` | `messages` | `ANTHROPIC_API_KEY` |

Use HTTPS for remote providers. Keep credentials out of URLs, player
door definitions, MCP arguments and the world database. The Realms reads
the service environment and passes explicit configuration to the shared
`doorgames-common/llm` client. Restart the worker to change the provider,
endpoint, key or installation concurrency (1–16, default 2).

In **Administration → NPC Intelligence → API**, select the protocol for
this world. **Test provider** sends a synthetic greeting using the saved
protocol and reports the result. This explicit test can
spend one request even when dialogue is off. Set the model, timeout
(1–8 seconds), daily caps and activation here. Saving stores a complete
per-world policy that takes precedence over environment defaults. Remove
the worker endpoint and restart to disconnect every managed world.
The installation shares one concurrency limit across worlds.

Each world defaults to 100 requests, 200,000 input tokens and 30,000
output tokens per board day. A zero limit stops requests. The worker
reserves a request, estimated input and 96 output tokens before sending,
then counts provider-reported usage when available. Timeouts and missing
usage keep the estimates. Review actual charges with the provider. An unavailable,
busy or over-budget service leaves the authored response intact.

The provider sees the NPC voice, goal, disposition, topic, authored
response, selected memories and any free text supplied for that turn.
These may include private player words or operator notes. Only enable
a trusted provider. Earlier notes can be used after enabling dialogue.
The game treats generated prose as flavor. It checks actions, revisions
and permissions itself. Generated promises or claims cannot move pieces,
spend gold, start missions or grant rewards. Leave background generation
off to keep every rollover and letter offline. When enabled the worker
can draft replies to pending letters before rollover.

## Diagnosing inference failures

Look for `NPC inference` in Afterbaud’s door logs. A standalone worker
can write JSON lines to `DOOR_LOG_FILE`. Without a pipe or file it uses
stderr. Set `AFTERBAUD_LOG_LEVEL=debug` for the standalone file logger
to include successful calls.

| Level | Meaning |
| --- | --- |
| ERROR | Invalid settings, rejected credentials or requests, or failed budget accounting |
| WARN | A timeout, connection failure, busy or unavailable service, rate limit, or unusable response |
| INFO | The daily request or token budget was exhausted |
| DEBUG | A generation succeeded or was canceled |

The `source` field distinguishes startup, operator settings, tests,
dialogue and letter drafts. Records include the world, reason and
elapsed milliseconds, with NPC ID, provider, API, model, board day and
HTTP status where applicable. They omit request and response bodies,
endpoints, credentials, private memories and player input.

Within a world, each failure reason and HTTP status logs at most once
per minute. The next occurrence after that window reports the number
of suppressed repeats. The budget notice appears once per board day.
A new policy revision or worker restart resets suppression. The limits
affect only logs. Each attempted generation still uses normal accounting
and the game keeps its built-in replies available.

## Who remembers what

The content pack supplies Orchard names and posts. The bundled
[`people.json`](internal/worker/people.json) supplies voices, goals,
friends and behavior. World SQLite stores overrides, private contacts,
relationships keyed by NPC and ruler, 24 recent decisions and a rolling
window of 24 memories including pinned notes. The command receipts,
Orchard journal and witness reports are separate historical records.
Forgetting a working note leaves those records intact. A board-day reset
preserves relationships. A fresh game database starts with the authored
cast, empty history and the worker defaults. A restored backup retains
that world's history.

Each contact uses the same decision rules. Scripted contacts offer
basic greetings and work. Reactive contacts also answer questions and
letters. Autonomous contacts can send a reminder, warning or thanks and
share public news with a friend when sociability exceeds discretion.
A story moves at most one link per board day and stops after three hops.
Private conversations never enter the rumor network automatically.
The first rescue sends the keeper a private account and creates a public
story without the ruler's identity. At a future toll-watch crossing a
friendly keeper adds three to the passage roll. A wary or fearful keeper
subtracts three. The game fixes that modifier on entry.

Use **NPC Intelligence → Behavior and memory** to choose a profile,
edit its voice or goal, inspect decisions, pin or forget a note and seed
news. Choose `builtin` to keep a character offline. Both `inherit` and
`llm` use the realm provider when enabled and always obey its limits.
External agents can continue to play rival rulers using player MCP.

## Player MCP

Start a session, run `list_nearby_npcs` and select an `npc_id`.
Use `get_conversation` with that ID and `session_id`. Choose from
`actions` and pass the returned `revision` as `expected_revision`
to `conversation_act`. For example, a first conversation might use

```json
{"session_id":"SESSION","npc_id":"westgate-sawyer","expected_revision":0,
 "command_id":"edda-1","action":"say","message":"How are the roads?"}
```

Use the same arguments to retry. Send a message only for `say` and
`write_letter`. Use `get_npc_relationship`, `get_npc_quests`,
`list_commitments`, `list_known_rumors` and `list_npc_correspondence`
to review this ruler's knowledge. Replies arrive through game mail.
A distant contact can receive letters after you meet.

## Operator MCP

Read policy and usage with `operator_get_inference_policy` and
`operator_get_inference_usage`. Pass the complete policy object with its
revision and an `api` from `available_apis` to
`operator_set_inference_policy`. Older callers that omit `api` retain
the current selection. The explicit
`operator_test_inference_provider` call requires edit access.

Read `operator_get_npc_behavior`, then pass one full profile with its
revision to `operator_set_npc_behavior`. Inspect `operator_locate_npc`,
`operator_get_npc_quests`, `operator_list_npc_goals` and
`operator_get_social_graph`. Use `operator_get_npc_relationships` with
both `npc_id` and `ruler_id` before `operator_edit_npc_memory`. Send
their IDs, the relationship revision and an operation. Supported
operations are `add`, `edit`, `forget`, `pin`, `unpin`, `clear`,
`consolidate` and `relationship`. Consolidation keeps pinned notes and
removes older notes down to eight where possible.

Use `operator_preview_npc_decision` with both IDs for an offline preview.
Review `operator_get_npc_decisions`, `operator_list_npc_correspondence`
and `operator_get_simulation_status`. Broad queries return up to 50
relationships. Provide IDs for an exact lookup. Seed public news with
`operator_seed_rumor` using `npc_id` and `text`. Read recent reports with
`operator_list_rumors` and follow one `rumor_id` with `operator_trace_rumor`.

Use `operator_list_npcs` in a selected world. Give `operator_inspect_npc`
an `npc_id` from the list. It shows the usual post and each unfinished
visit where the character is still present. Rescue and relief workers
have distinct identities even where they use the same tactical figure ID.
Send `npc_id`, `revision` and `name` to `operator_edit_npc`. An empty
name restores the pack default. Edits apply to future visits. Reload
after an edit conflict or a change of content version.

## Speaking to the keeper

Enter Drowned Orchard at the keeper’s footbridge. Select the keeper
before resolving parley. Ask about the crossings or the crew. Each
question is available once per visit and leaves the gate decision open.

With a player MCP session, call `list_known_npcs` and pass an observed
`npc_id` to `inspect_npc`. Send a returned action as `order` to `act`
with `site`, the `scene_revision` as `expected_revision`, the session ID
and a fresh command ID. Use the same arguments to retry. The same
questions appear in `get_scene`. Read the ruler’s replies with
`get_social_journal`, passing `next_cursor` as `after_cursor` while
`more` is true. Contacts are recorded on entry or when asking a question
in a visit saved before the upgrade.

## Who told the keeper?

When both original workers reach shelter and the company completes the
rescue, the first pruner reports the deed to the keeper. Ask about the
crew on a relief visit to hear the keeper recognize the rescuing ruler.
The report uses the witness’s name at the time of rescue. An operator
can trace the source, board day and original encounter revision with
`operator_list_npc_memories` using `npc_id` of `keeper-halwen` and an
optional `ruler_id`. Only rescues completed after this update send reports.
