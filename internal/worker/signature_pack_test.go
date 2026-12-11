package worker

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

func TestInstalledSignaturePackRenamesNewEncountersOnly(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	start := func(player int64, name string) world.Scope {
		caller := doormcp.Caller{BoardID: "board", PlayerID: player, World: config.WorldID, Grant: "signature", Play: true}
		owner := mcpOwner(caller)
		ruler := createTestRuler(t, ctx, client, owner, name)
		scope, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
		if err != nil {
			t.Fatal(err)
		}
		return scope
	}
	older := start(41, "Older")
	before, err := client.StartSignature(ctx, world.WestgateStart{
		Scope: older, Site: expedition.TannerySite, Approach: expedition.SignatureSouth, CommandID: "older-tannery",
	})
	if err != nil || before.Scene.Title != "Cinder Tannery" {
		t.Fatalf("older start = %q, %v", before.Scene.Title, err)
	}

	source := bytes.Replace(builtinSignatureSource(t), []byte(`"version": "2.0.0"`), []byte(`"version": "2.1.0"`), 1)
	source = bytes.Replace(source, []byte(`"name": "Cinder Tannery"`), []byte(`"name": "Old Cinder Works"`), 1)
	installed, err := client.InstallSignaturePack(ctx, world.SignaturePackInstall{WorldID: config.WorldID, Source: source})
	if err != nil || installed.Version != "2.1.0" {
		t.Fatalf("install = %+v, %v", installed, err)
	}
	conflict := bytes.Replace(source, []byte(`"Old Cinder Works"`), []byte(`"Other Works"`), 1)
	_, err = client.InstallSignaturePack(ctx, world.SignaturePackInstall{WorldID: config.WorldID, Source: conflict})
	checkRemoteError(t, err, "westgate_illegal")

	newer := start(43, "Newer")
	sites, err := client.SignatureSites(ctx, newer)
	if err != nil || len(sites) != 4 || sites[0].Name != "Old Cinder Works" {
		t.Fatalf("sites = %+v, %v", sites, err)
	}
	after, err := client.StartSignature(ctx, world.WestgateStart{
		Scope: newer, Site: expedition.TannerySite, Approach: expedition.SignatureSouth, CommandID: "newer-tannery",
	})
	if err != nil || after.Scene.Title != "Old Cinder Works" || after.Scene.PackVersion != "2.1.0" {
		t.Fatalf("newer start = %q %s, %v", after.Scene.Title, after.Scene.PackVersion, err)
	}
	resumed, err := client.Signature(ctx, world.SiteScope{Scope: older, Site: expedition.TannerySite})
	if err != nil || resumed.Title != "Cinder Tannery" {
		t.Fatalf("the fight in progress should keep its words: %q, %v", resumed.Title, err)
	}
}

func builtinSignatureSource(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("../expedition/signature-encounters.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestInstalledPackAddsABrandNewSite(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 44, World: config.WorldID, Grant: "signature", Play: true}
	owner := mcpOwner(caller)
	ruler := createTestRuler(t, ctx, client, owner, "Explorer")
	scope, err := client.StartSession(ctx, world.RulerRef{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
	if err != nil {
		t.Fatal(err)
	}
	region := defaultRegion(config.WorldID)
	var open, closed []int
	for q := -3; q <= 3 && (open == nil || closed == nil); q++ {
		for r := -3; r <= 3; r++ {
			tile := region.At(travel.Hex{Q: q, R: r})
			if tile.Passable && open == nil && (q != 0 || r != 0) && abs(q)+abs(r) <= 2 {
				open = []int{q, r}
			} else if !tile.Passable && closed == nil {
				closed = []int{q, r}
			}
		}
	}
	if open == nil {
		t.Fatal("no open ground near the start")
	}
	withCellar := func(version string, hex []int) []byte {
		var raw map[string]any
		if err := json.Unmarshal(builtinSignatureSource(t), &raw); err != nil {
			t.Fatal(err)
		}
		raw["version"] = version
		var cellar map[string]any
		blob, _ := json.Marshal(raw["sites"].([]any)[0])
		_ = json.Unmarshal(blob, &cellar)
		cellar["id"], cellar["name"], cellar["hex"] = "mill-cellar", "Mill Cellar", hex
		raw["sites"] = append(raw["sites"].([]any), cellar)
		data, _ := json.Marshal(raw)
		return data
	}
	if closed != nil {
		_, err = client.InstallSignaturePack(ctx, world.SignaturePackInstall{WorldID: config.WorldID, Source: withCellar("2.2.0", closed)})
		checkRemoteError(t, err, "westgate_illegal")
	}
	if _, err := client.InstallSignaturePack(ctx, world.SignaturePackInstall{WorldID: config.WorldID, Source: withCellar("2.3.0", open)}); err != nil {
		t.Fatal(err)
	}
	sites, err := client.SignatureSites(ctx, scope)
	if err != nil || len(sites) != 5 || sites[4].ID != "mill-cellar" || sites[4].Hex != [2]int{open[0], open[1]} {
		t.Fatalf("sites = %+v, %v", sites, err)
	}
	entry, err := client.StartSignature(ctx, world.WestgateStart{
		Scope: scope, Site: "mill-cellar", Approach: expedition.SignatureNorth, CommandID: "cellar",
	})
	if err != nil || entry.Scene.Title != "Mill Cellar" || entry.Scene.Look != "tannery" {
		t.Fatalf("cellar = %q %q, %v", entry.Scene.Title, entry.Scene.Look, err)
	}
}

func abs(n int) int { return max(n, -n) }
