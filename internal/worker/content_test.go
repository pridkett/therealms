package worker

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/content"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestWestgatePackUpgradesKeepLiveRulesAndArtAcrossRestart(t *testing.T) {
	config := testConfig(t)
	client, stop, ctx := runTimedWorld(t, config)
	start := func(scope world.Scope) world.WestgateScene {
		t.Helper()
		receipt, err := client.StartWestgate(ctx, world.WestgateStart{Scope: scope, CommandID: "enter",
			Approach: expedition.ApproachGallery, PartySize: 1})
		if err != nil {
			t.Fatal(err)
		}
		return receipt.Scene
	}
	makeRuler := func(player, name string) world.Scope {
		t.Helper()
		owner := world.OwnerRef{WorldID: config.WorldID, OwnerID: player}
		ruler := createTestRuler(t, ctx, client, owner, name)
		scope, err := client.StartSession(ctx, world.RulerRef{WorldID: config.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
		if err != nil {
			t.Fatal(err)
		}
		return scope
	}
	oldScope := makeRuler("old-ruler", "Mara")
	old := start(oldScope)
	pack, err := expedition.BuiltInContent()
	if err != nil {
		t.Fatal(err)
	}
	pack.Version = "1.2.0"
	winch := pack.Features[expedition.WinchID]
	winch.Script = "winch-cue"
	pack.Features[expedition.WinchID] = winch
	pack.Scripts["winch-cue"] = `def resolve(scene):
    if scene["pin_freed"]:
        return {"effect": "allow", "message": "Original winch inspection goes ahead."}
    return None
`
	first := contentBytes(t, pack)
	if info, err := client.InstallContent(ctx, config.WorldID, first); err != nil || info.Version != pack.Version {
		t.Fatalf("first compatible pack = %+v, %v", info, err)
	}
	pinnedScope := makeRuler("pinned-ruler", "Lyra")
	pinned := start(pinnedScope)
	if old.PackVersion != expedition.BuiltinWestgatePack || pinned.PackVersion != "1.2.0" || pinned.ArtRevision != old.ArtRevision {
		t.Fatalf("the worker did not pin content and existing art independently: %s / %s", old.PackVersion, pinned.PackVersion)
	}
	pack.Scripts["winch-cue"] = strings.ReplaceAll(pack.Scripts["winch-cue"], "Original", "Replacement")
	_, err = client.InstallContent(ctx, config.WorldID, contentBytes(t, pack))
	checkRemoteError(t, err, "content_version_conflict")
	pack.Version = "1.3.0"
	if info, err := client.InstallContent(ctx, config.WorldID, contentBytes(t, pack)); err != nil || info.Version != pack.Version {
		t.Fatalf("replacement pack = %+v, %v", info, err)
	}
	pack.Version = "1.4.0"
	pack.Scripts["winch-cue"] = "def resolve(scene):\n    return scene.clear()"
	_, err = client.InstallContent(ctx, config.WorldID, contentBytes(t, pack))
	checkRemoteError(t, err, "content_invalid")
	if info, err := client.ContentStatus(ctx, config.WorldID); err != nil || info.Version != "1.3.0" {
		t.Fatalf("invalid script displaced the working pack: %+v, %v", info, err)
	}
	stop()
	client, _, ctx = runTimedWorld(t, config)

	read := func(scope world.Scope) world.WestgateScene {
		t.Helper()
		scene, err := client.Westgate(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		return scene
	}
	order := func(scope world.Scope, scene world.WestgateScene, kind expedition.Action) world.WestgateReceipt {
		t.Helper()
		index := slices.IndexFunc(scene.Actions, func(a expedition.Command) bool { return a.Kind == kind })
		if index < 0 {
			t.Fatalf("saved %s encounter has no %s order", scene.PackVersion, kind)
		}
		receipt, err := client.OrderWestgate(ctx, world.WestgateOrder{Scope: scope, CommandID: string(kind),
			Revision: scene.Revision, Order: scene.Actions[index]})
		if err != nil {
			t.Fatal(err)
		}
		return receipt
	}
	if saved := read(oldScope); saved.PackVersion != old.PackVersion || saved.ArtRevision != old.ArtRevision {
		t.Fatalf("the saved builtin encounter changed revisions: %+v", saved)
	}
	order(oldScope, read(oldScope), expedition.FreePin)
	resumed := read(pinnedScope)
	result := order(pinnedScope, resumed, expedition.TurnWinch)
	if result.Scene.PackVersion != pinned.PackVersion || result.Scene.ArtRevision != pinned.ArtRevision ||
		!slices.ContainsFunc(result.Events, func(e expedition.Event) bool { return e.Text == "Original winch inspection goes ahead." }) {
		t.Fatalf("the saved encounter picked up the newer rule: %s / %+v", result.Scene.PackVersion, result.Events)
	}
	if fresh := start(makeRuler("new-ruler", "Tess")); fresh.PackVersion != "1.3.0" {
		t.Fatalf("new encounter opened using pack %s", fresh.PackVersion)
	}
	if info, err := client.UseBuiltinContent(ctx, config.WorldID); err != nil || info.Version != expedition.BuiltinWestgatePack {
		t.Fatalf("restored builtin = %+v, %v", info, err)
	}
	if saved := read(pinnedScope); saved.PackVersion != pinned.PackVersion {
		t.Fatalf("restoring the builtin replaced a saved version: %s", saved.PackVersion)
	}
}

func contentBytes(t *testing.T, pack content.Pack) []byte {
	t.Helper()
	data, err := json.Marshal(pack)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
