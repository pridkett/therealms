# The people of the March

Start with a rescue that the keeper can remember. A ruler should be able
to meet the keeper, help the crew and return after a restart to find that
the news reached her. All of this should work offline.

## Rollout

1. [Orchard cast](https://github.com/pridkett/therealms/issues/223).
   Use the active pack as the source of names, motives and posts. Store
   realm overrides in SQLite. A site may have several live copies.
2. [Graphical administration](https://github.com/pridkett/therealms/issues/224).
   Use the operator service for both the illustrated door and MCP.
3. [Player contact](https://github.com/pridkett/therealms/issues/225).
   Offer authored choices from visible actors. Check access again on
   submission. Record the interaction with the command receipt.
4. [Reports](https://github.com/pridkett/therealms/issues/226).
   Deliver a first-hand account from the rescued crew. Preserve its source
   and let the keeper recognize that ruler on a later visit.

## Operator tools

Use `operator_list_npcs` in a selected world. Give `operator_inspect_npc`
an `npc_id` from the list. It shows the usual post and each unfinished
visit where the character is still present. Rescue and relief workers
have distinct identities even where they use the same tactical figure ID.
Send `npc_id`, `revision` and `name` to `operator_edit_npc`. An empty
name restores the pack default. Edits apply to future visits. Reload
after an edit conflict or a change of content version.

## Longer term

Extend the same identity and event records to other sites, promises,
relationships, rumors and travel. Record the source, recipient, visibility
and delivery time of each report. Keep private knowledge scoped to a
ruler. Preserve learned state across rollover and movement resets. A new
world starts with just its authored cast. Backups include realm history.

Start with deterministic decisions. Later a shared optional provider
could choose among legal actions under an explicit budget, with zero
background calls by default. The worker checks the latest state and
commits the result. On timeout use the built-in policy. External rival
rulers continue to play through the ordinary player MCP catalog.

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
