package worker

import (
	"crypto/rand"
	"strings"
	"sync"
	"testing"

	"github.com/pridkett/therealms/internal/artpack"
	"github.com/pridkett/therealms/world"
)

func TestManagedRealmPersistsWithIndependentSettingsAndPlayers(t *testing.T) {
	config := testConfig(t)
	base, stop, ctx := runTimedWorld(t, config)
	limit := int64(1)
	movement := world.MovementRules{DailyHexes: 10, UnitsPerHex: 4}
	request := world.CreateRealm{
		ParentID: config.WorldID, RequestID: strings.ToLower(rand.Text()), Name: "Riverside",
		PlayerLimit: &limit, Movement: &movement,
	}
	type result struct {
		profile world.RealmProfile
		err     error
	}
	results := make(chan result, 2)
	var creates sync.WaitGroup
	for range 2 {
		creates.Go(func() {
			profile, err := base.CreateRealm(ctx, request)
			results <- result{profile, err}
		})
	}
	creates.Wait()
	first, second := <-results, <-results
	if first.err != nil || second.err != nil || first.profile != second.profile || first.profile.Name != request.Name {
		t.Fatalf("duplicate creation results: %+v, %+v", first, second)
	}
	id := first.profile.ID
	different := request
	different.Movement = &world.MovementRules{DailyHexes: 5, UnitsPerHex: 4}
	_, err := base.CreateRealm(ctx, different)
	checkRemoteError(t, err, "creation_id_conflict")
	child := base.ForRealm(id)
	_, err = base.Status(ctx, id)
	checkRemoteError(t, err, "wrong_world")
	_, err = child.Status(ctx, config.WorldID)
	checkRemoteError(t, err, "wrong_world")
	root, err := base.OperatorStatus(ctx, config.WorldID)
	if err != nil || root.MovementRules != world.DefaultMovementRules() {
		t.Fatalf("root movement = %+v, %v", root.MovementRules, err)
	}
	status, err := child.OperatorStatus(ctx, id)
	if err != nil || status.MovementRules.Allowance() != 40 || status.MovementRules.EffectiveOn != status.Calendar.BoardDay {
		t.Fatalf("managed movement = %+v, %v", status.MovementRules, err)
	}
	next, err := child.SetMovementRules(ctx, world.TravelSettings{WorldID: id, MovementRules: world.MovementRules{DailyHexes: 11, UnitsPerHex: 4}})
	if err != nil || next.Allowance() != 44 || next.EffectiveOn == status.Calendar.BoardDay {
		t.Fatalf("scheduled managed movement = %+v, %v", next, err)
	}
	player := world.OwnerRef{WorldID: id, OwnerID: "first-player"}
	other := world.OwnerRef{WorldID: id, OwnerID: "second-player"}
	for _, name := range []string{"First", "Second"} {
		if _, err := child.CreateRuler(ctx, world.CreateRuler{OwnerRef: player, RequestID: name, Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	_, err = child.CreateRuler(ctx, world.CreateRuler{OwnerRef: other, RequestID: "new", Name: "Another"})
	checkRemoteError(t, err, "realm_full")
	if err := child.SetRulerLimit(ctx, world.RulerLimit{OwnerRef: world.OwnerRef{WorldID: id}, Limit: &limit}); err != nil {
		t.Fatal(err)
	}
	_, err = child.CreateRuler(ctx, world.CreateRuler{OwnerRef: player, RequestID: "extra", Name: "Extra"})
	checkRemoteError(t, err, "ruler_limit")

	pack, err := artpack.ReadManifest("../../examples/art-packs/copper-river/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	installed, err := child.InstallArt(ctx, id, pack)
	if err != nil {
		t.Fatal(err)
	}
	edit := world.UpdateRealm{ID: id, Cover: world.UplandWorldCover, ArtRevision: world.BuiltinArtRevision}
	if err := child.UpdateRealm(ctx, edit); err != nil {
		t.Fatal(err)
	}
	if err := child.UpdateRealm(ctx, world.UpdateRealm{ID: id, ArtRevision: installed.Revision}); err != nil {
		t.Fatal(err)
	}
	if err := child.UpdateRealm(ctx, world.UpdateRealm{
		ID: id, Cover: world.RiverWorldCover, ArtRevision: "missing",
	}); err == nil {
		t.Fatal("unknown art revision accepted")
	}
	if err := child.UpdateRealm(ctx, world.UpdateRealm{
		ID: id, Settings: &world.RealmSettings{Name: "Stoneford", PlayerLimit: &limit},
	}); err != nil {
		t.Fatal(err)
	}
	stop()

	base, _, ctx = runTimedWorld(t, config)
	realms, err := base.RealmCatalog(ctx, config.WorldID)
	if err != nil || len(realms) != 2 || realms[1].ID != id || realms[1].Name != "Stoneford" || realms[1].Cover != world.UplandWorldCover {
		t.Fatalf("reopened catalog = %+v, %v", realms, err)
	}
	child = base.ForRealm(id)
	saved, err := child.RealmConfiguration(ctx, id)
	if err != nil || saved.PlayerLimit == nil || *saved.PlayerLimit != 1 || saved.PlayerCount != 1 ||
		saved.ArtRevision != installed.Revision || len(saved.ArtPacks) != 2 {
		t.Fatalf("reopened settings = %+v, %v", saved, err)
	}
	page, err := child.ListRulers(ctx, world.RulerQuery{OwnerRef: player})
	if err != nil || len(page.Rulers) != 2 {
		t.Fatalf("reopened rulers = %+v, %v", page, err)
	}
	player.WorldID = config.WorldID
	page, err = base.ListRulers(ctx, world.RulerQuery{OwnerRef: player})
	if err != nil || len(page.Rulers) != 0 {
		t.Fatalf("managed rulers leaked into root world: %+v, %v", page, err)
	}
}
