package worker

import (
	"bytes"
	"os"
	"testing"

	"github.com/pridkett/doorgames-common/doormcp"
	"github.com/pridkett/therealms/world"
)

func TestInstalledMarketPackRewordsTheRoutes(t *testing.T) {
	config := testConfig(t)
	client, _, ctx := runTimedWorld(t, config)
	caller := doormcp.Caller{BoardID: "board", PlayerID: 44, World: config.WorldID, Grant: "market-pack", Play: true}
	owner := mcpOwner(caller)
	_, scope := foundRecruitTown(t, ctx, client, owner, "Wren", "westgate-ford", 1)
	if view := getTrade(t, ctx, client, scope); view.Text == nil || view.Wagons[0].Name != "Old Bramble" {
		t.Fatalf("the shipped pack did not name the wagon: %+v", view.Wagons)
	}
	source, err := os.ReadFile("../marketpack/old-march.json")
	if err != nil {
		t.Fatal(err)
	}
	source = bytes.Replace(source, []byte(`"version": "1.0.0"`), []byte(`"version": "1.1.0"`), 1)
	source = bytes.Replace(source, []byte(`"Old Bramble"`), []byte(`"Dun Cob"`), 1)
	installed, err := client.InstallMarketPack(ctx, world.MarketPackInstall{WorldID: config.WorldID, Source: source})
	if err != nil || installed.Version != "1.1.0" {
		t.Fatalf("install = %+v, %v", installed, err)
	}
	conflict := bytes.Replace(source, []byte(`"Dun Cob"`), []byte(`"Other Cob"`), 1)
	_, err = client.InstallMarketPack(ctx, world.MarketPackInstall{WorldID: config.WorldID, Source: conflict})
	checkRemoteError(t, err, "westgate_illegal")
	if view := getTrade(t, ctx, client, scope); view.Wagons[0].Name != "Dun Cob" || view.Text.Version != "1.1.0" {
		t.Fatalf("the installed pack did not rename the wagon: %+v", view.Wagons)
	}
}
