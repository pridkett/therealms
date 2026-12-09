package worker

import (
	"reflect"
	"slices"
	"testing"

	"github.com/pridkett/therealms/internal/court"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestOperatorCharacterFullPatchAndOptimisticSave(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	client, _, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	company := buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Fighter, founder.Ranger})
	character := world.OperatorCharacterRef{WorldID: ref.WorldID, RulerID: ref.RulerID, HeroID: company.Heroes[0].ID}
	view, err := client.OperatorCharacter(ctx, character)
	if err != nil || !view.Active || view.EncounterLocked || view.Reserve || view.Revision != company.Revision || len(view.Catalog.Weapons) == 0 {
		t.Fatalf("open operator character = %+v, %v", view, err)
	}
	name, weapon, armor, kit := "Indra Mistwalker", "shortbow", "robes", "axe-and-shield"
	hp, maxHP, level, gold := 27, 30, 13, 881
	class, ancestry, background, gender := founder.Wizard, founder.Gnome, founder.Acolyte, founder.Male
	appearance := view.Hero.Appearance
	appearance.Face, appearance.Palette, appearance.HairColor, appearance.FacialHair = "round", "slate", "blue", "beard"
	appearance.Seed++ // Updating look settings keeps the exact appearance identity.
	shield := false
	scores := founder.Scores{Strength: 18, Dexterity: 18, Constitution: 18, Intelligence: 18, Wisdom: 18, Charisma: 18}
	experience := founder.Experience{Numerator: 73145, Denominator: 3}
	prepared := []founder.PreparedUse{{Spell: founder.Spell(expedition.Fireball), Prepared: 40, Remaining: 37}}
	pack := []founder.Item{{ID: "arrow", Quantity: 79}, {ID: "lock-tools", Quantity: 2}}
	edit := world.OperatorCharacterEdit{OperatorCharacterRef: character, Revision: view.Revision,
		OperatorCharacterChanges: world.OperatorCharacterChanges{
			Name: &name, HP: &hp, MaxHP: &maxHP, Level: &level, CompanyGold: &gold, Class: &class, Ancestry: &ancestry,
			Gender: &gender, Background: &background, Appearance: &appearance, Scores: &scores, Experience: &experience,
			KitID: &kit, WeaponID: &weapon, ArmorID: &armor, Shield: &shield, Pack: &pack, Prepared: &prepared,
		}}
	_, err = client.EditOperatorCharacter(ctx, edit)
	checkRemoteError(t, err, "character_active")
	edit.AcknowledgeActive = true
	saved, err := client.EditOperatorCharacter(ctx, edit)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Revision != view.Revision+1 || !saved.Active || saved.CompanyGold != gold || saved.Hero.Name != name ||
		saved.Hero.HP != hp || saved.Hero.MaxHP != maxHP || saved.Hero.Level != level || saved.Hero.Experience != experience ||
		saved.Hero.Scores != scores || saved.Hero.Class != class || saved.Hero.Ancestry != ancestry || saved.Hero.Background != background ||
		saved.Hero.Gender != gender || saved.Hero.Appearance.HairColor != "blue" || saved.Hero.Appearance.Palette != "slate" ||
		saved.Hero.Appearance.Seed != view.Hero.Appearance.Seed || saved.Hero.Gear.Weapon.ID != weapon || saved.Hero.Gear.Armor.ID != armor ||
		saved.Hero.Gear.ID != kit || saved.Hero.Gear.Shield || !slices.Equal(saved.Hero.Prepared, prepared) ||
		len(saved.Hero.Gear.Pack) != 2 || saved.Hero.Gear.Pack[0].Quantity != 79 || saved.Hero.Gear.Pack[0].Name != "Arrows" {
		t.Fatalf("saved character = %+v", saved.Hero)
	}
	companyOnDisk, err := client.Founder(ctx, scope)
	if err != nil || !reflect.DeepEqual(companyOnDisk.Heroes[0], saved.Hero) ||
		!reflect.DeepEqual(companyOnDisk.Heroes[1], company.Heroes[1]) || companyOnDisk.Purse != gold {
		t.Fatalf("normal gameplay sees a different company: %+v, %v", companyOnDisk, err)
	}
	_, err = client.EditOperatorCharacter(ctx, edit)
	checkRemoteError(t, err, "character_changed")
	edit.Revision = saved.Revision
	edit.OperatorCharacterChanges = world.OperatorCharacterChanges{HP: &hp, MaxHP: &level}
	_, err = client.EditOperatorCharacter(ctx, edit)
	checkRemoteError(t, err, "invalid_character_edit")
	seed := uint64(9274)
	edit.OperatorCharacterChanges = world.OperatorCharacterChanges{AppearanceSeed: &seed}
	restyled, err := client.EditOperatorCharacter(ctx, edit)
	if err != nil || restyled.Hero.Appearance != saved.Hero.Appearance.WithSeed(seed) {
		t.Fatalf("seed override did not regenerate the saved appearance: %+v, %v", restyled.Hero.Appearance, err)
	}
	character.WorldID = "other-realm"
	_, err = client.OperatorCharacter(ctx, character)
	checkRemoteError(t, err, "wrong_world")
}

func TestOperatorCharacterPreservesRunningEncounterAndLaterCompany(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	client, _, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	company := buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Fighter})
	character := world.OperatorCharacterRef{WorldID: ref.WorldID, RulerID: ref.RulerID, HeroID: company.Heroes[0].ID}
	active, err := client.StartWestgate(ctx, world.WestgateStart{
		Scope: scope, CommandID: "active-westgate", Approach: expedition.ApproachGallery, UseCompany: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	view, err := client.OperatorCharacter(ctx, character)
	if err != nil || !view.Active || !view.EncounterLocked {
		t.Fatalf("character currently in Westgate = %+v, %v", view, err)
	}
	hp, name := 1, "New company name"
	edit := world.OperatorCharacterEdit{
		OperatorCharacterRef: character, Revision: view.Revision, AcknowledgeActive: true,
		OperatorCharacterChanges: world.OperatorCharacterChanges{HP: &hp, Name: &name},
	}
	_, err = client.EditOperatorCharacter(ctx, edit)
	checkRemoteError(t, err, "character_in_encounter")
	experience := founder.Experience{Numerator: 700, Denominator: 1}
	edit.HP, edit.Experience = nil, &experience
	updated, err := client.EditOperatorCharacter(ctx, edit)
	if err != nil || updated.Hero.Name != name || updated.Hero.HP != view.Hero.HP {
		t.Fatalf("safe edit during encounter = %+v, %v", updated, err)
	}
	stair, err := client.OrderWestgate(ctx, world.WestgateOrder{
		Scope: scope, CommandID: "active-stair", Revision: active.Scene.Revision,
		Order: expedition.Command{Kind: expedition.Move, At: expedition.Point{X: 11, Y: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	closed, err := client.OrderWestgate(ctx, world.WestgateOrder{
		Scope: scope, CommandID: "active-retreat", Revision: stair.Scene.Revision, Order: expedition.Command{Kind: expedition.Retreat},
	})
	if err != nil || closed.Scene.Result == nil {
		t.Fatalf("close Westgate = %+v, %v", closed.Scene, err)
	}
	after, err := client.OperatorCharacter(ctx, character)
	if err != nil || after.EncounterLocked || after.Hero.Name != name || after.Hero.Experience.Numerator < experience.Numerator {
		t.Fatalf("closing Westgate overwrote operator edits: %+v, %v", after.Hero, err)
	}
	edit.Revision, edit.HP = after.Revision, &hp
	if updated, err = client.EditOperatorCharacter(ctx, edit); err != nil || updated.Hero.HP != hp {
		t.Fatalf("health edit after Westgate = %+v, %v", updated, err)
	}
}

func TestOperatorCharacterRechecksControllerPresenceAtSave(t *testing.T) {
	start := instant("2026-12-09T12:00:00Z")
	config, clock := timedConfig(t, start)
	client, _, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	company := buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Fighter})
	ref.PresenceLease = true
	if _, err := client.StartSession(ctx, ref); err != nil {
		t.Fatal(err)
	}
	id := world.OperatorCharacterRef{WorldID: ref.WorldID, RulerID: ref.RulerID, HeroID: company.Heroes[0].ID}
	clock.Store(start.Add(battlePresenceTimeout).UnixNano())
	offline, err := client.OperatorCharacter(ctx, id)
	if err != nil || offline.Active {
		t.Fatalf("expired leased controller is still active: %v, %v", offline.Active, err)
	}
	if _, err := client.StartSession(ctx, ref); err != nil {
		t.Fatal(err)
	}
	gold := 150
	edit := world.OperatorCharacterEdit{OperatorCharacterRef: id, Revision: offline.Revision,
		OperatorCharacterChanges: world.OperatorCharacterChanges{CompanyGold: &gold}}
	_, err = client.EditOperatorCharacter(ctx, edit)
	checkRemoteError(t, err, "character_active")
	edit.AcknowledgeActive = true
	online, err := client.EditOperatorCharacter(ctx, edit)
	if err != nil || !online.Active || online.CompanyGold != gold {
		t.Fatalf("acknowledged edit after reconnection = %+v, %v", online, err)
	}
}

func TestOperatorCharacterRevivesDeadFieldAndGoneReserve(t *testing.T) {
	config, _ := timedConfig(t, instant("2026-12-09T12:00:00Z"))
	client, stop, ctx := runTimedWorld(t, config)
	ref, scope := createWestgateFounder(t, ctx, client, config.WorldID)
	company := buildWestgateCompany(t, ctx, client, scope, []founder.Class{founder.Fighter, founder.Ranger})
	stop()
	dead, gone := company.Heroes[0], company.Heroes[1]
	dead.HP = -10
	gone.HP, gone.Destroyed = -16, true
	ctx = t.Context()
	s, err := openStore(ctx, config.Database, config.WorldID)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	key := founderRuler(scope)
	company.Heroes = []founder.Hero{dead}
	if _, err := founder.Save(ctx, tx, key, company); err != nil {
		t.Fatal(err)
	}
	stationed := court.Reserve{Hero: gone, Status: court.Stationed, Site: "reserve-site", SiteName: "Stoneford"}
	if err := saveCourt(ctx, tx, key, court.State{Reserve: []court.Reserve{stationed}}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	client, _, ctx = runTimedWorld(t, config)
	player, err := client.OperatorPlayer(ctx, ref.WorldID, ref.RulerID)
	if err != nil || len(player.Heroes) != 2 || player.Heroes[0].Condition != founder.Dead || player.Heroes[1].Condition != founder.Gone || !player.Heroes[1].Reserve {
		t.Fatalf("player discovery missed dead or gone heroes: %+v, %v", player.Heroes, err)
	}
	for _, summary := range player.Heroes {
		id := world.OperatorCharacterRef{WorldID: ref.WorldID, RulerID: ref.RulerID, HeroID: summary.ID}
		before, err := client.OperatorCharacter(ctx, id)
		if err != nil || before.Reserve != summary.Reserve || before.Hero.Condition() != summary.Condition {
			t.Fatalf("load fallen hero %s = %+v, %v", id.HeroID, before, err)
		}
		edit := world.OperatorCharacterEdit{OperatorCharacterRef: id, Revision: before.Revision,
			AcknowledgeActive: true, OperatorCharacterChanges: world.OperatorCharacterChanges{Revive: true}}
		revived, err := client.EditOperatorCharacter(ctx, edit)
		if err != nil || revived.Hero.Condition() != founder.Conscious || revived.Hero.HP != 1 ||
			revived.Revision != before.Revision+1 || revived.Hero.Location != before.Hero.Location || revived.Reserve != before.Reserve {
			t.Fatalf("revive %+v = %+v, %v", summary, revived.Hero, err)
		}
		_, err = client.EditOperatorCharacter(ctx, edit)
		checkRemoteError(t, err, "character_changed")
	}
	updated, err := client.OperatorPlayer(ctx, ref.WorldID, ref.RulerID)
	if err != nil || updated.Heroes[0].Condition != founder.Conscious || updated.Heroes[1].Condition != founder.Conscious || !updated.Heroes[1].Reserve {
		t.Fatalf("revival was not saved across both repositories: %+v, %v", updated.Heroes, err)
	}
}
