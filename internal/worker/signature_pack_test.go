package worker

import (
	"bytes"
	"os"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/internal/expedition"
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

	source := bytes.Replace(builtinSignatureSource(t), []byte(`"version": "1.1.0"`), []byte(`"version": "1.2.0"`), 1)
	source = bytes.Replace(source, []byte(`"name": "Cinder Tannery"`), []byte(`"name": "Old Cinder Works"`), 1)
	installed, err := client.InstallSignaturePack(ctx, world.SignaturePackInstall{WorldID: config.WorldID, Source: source})
	if err != nil || installed.Version != "1.2.0" {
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
	if err != nil || after.Scene.Title != "Old Cinder Works" || after.Scene.PackVersion != "1.2.0" {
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
