package founder

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestSavedFounderGenderAndLegacyUpdates(t *testing.T) {
	state := apply(t, State{}, Command{Kind: ChooseTown, TownID: "westgate-ford"})
	state = apply(t, state, Command{Kind: BeginHero, Class: Ranger})
	draft := *state.Pending
	if draft.Gender != DefaultGender || draft.VisualIdentity().Gender != DefaultGender {
		t.Fatalf("new draft did not use the compatibility default: %+v", draft)
	}
	invalid := draft
	invalid.Gender = "unknown"
	rejected(t, state, Command{Kind: UpdateDraft, Draft: &invalid}, ErrInvalid)

	draft.Gender = Male
	state = apply(t, state, Command{Kind: UpdateDraft, Draft: &draft})
	legacyDraft := *state.Pending
	legacyDraft.Gender = ""
	state = apply(t, state, Command{Kind: UpdateDraft, Draft: &legacyDraft})
	state = apply(t, state, Command{Kind: SaveHero})
	saved := state.Heroes[0]
	if saved.Gender != Male || saved.VisualIdentity().Gender != Male || saved.draft().Gender != Male {
		t.Fatalf("saved or reopened gender changed: %+v", saved)
	}

	encoded, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	var reloaded State
	if err := json.Unmarshal(encoded, &reloaded); err != nil || reloaded.Heroes[0].Gender != Male {
		t.Fatalf("persisted gender did not reload: %+v, %v", reloaded.Heroes, err)
	}
	legacyHero := saved
	legacyHero.Gender = ""
	if appearance := legacyHero.VisualIdentity(); appearance.Gender != DefaultGender ||
		appearance.WeaponID != saved.Gear.Weapon.ID || legacyHero.draft().Gender != DefaultGender {
		t.Fatalf("legacy hero did not retain its loadout with the default gender: %+v", appearance)
	}

	female := Female
	reopened := apply(t, reloaded, Command{Kind: BeginHero, HeroID: saved.ID})
	tampered := *reopened.Pending
	tampered.HeroID, tampered.Gender = "", female
	rejected(t, reopened, Command{Kind: UpdateDraft, Draft: &tampered}, ErrInvalid)
	tampered.Gender = ""
	reopened = apply(t, reopened, Command{Kind: UpdateDraft, Draft: &tampered})
	reopened = apply(t, reopened, Command{Kind: SaveHero})
	if reopened.Heroes[0].Gender != Male {
		t.Fatal("saving an existing hero changed their gender")
	}

	reloaded = apply(t, reopened, Command{Kind: Confirm})
	reloaded.Heroes[0].HP = 2
	saved = reloaded.Heroes[0]
	appearance := Appearance{Face: "scarred", Palette: "ember"}
	rejected(t, reloaded, Command{Kind: ChangeAppearance, HeroID: saved.ID, Gender: &female}, ErrInvalid)
	rejected(t, reloaded, Command{Kind: ChangeAppearance, HeroID: saved.ID, Appearance: &appearance, Gender: &female}, ErrInvalid)
	changed := apply(t, reloaded, Command{Kind: ChangeAppearance, HeroID: saved.ID, Appearance: &appearance})
	want := saved
	want.Appearance = appearance
	if !reflect.DeepEqual(changed.Heroes[0], want) {
		t.Fatalf("appearance-only command changed saved gender: %+v", changed.Heroes[0])
	}
	bad := Gender("unknown")
	rejected(t, changed, Command{Kind: ChangeAppearance, HeroID: want.ID, Gender: &bad}, ErrInvalid)
}

func TestIndependentAppearanceAndLegacyScar(t *testing.T) {
	legacy := Appearance{Face: "scarred", Palette: "ember"}
	if !validAppearance(legacy) || legacy.FaceShape() != "broad" || !legacy.HasScar() ||
		legacy.EffectiveFacialHair() != "natural" || legacy.EffectiveHairColor() != "natural" {
		t.Fatalf("legacy appearance was not recognized: %+v", legacy)
	}
	edited := legacy.Normalized()
	if !validAppearance(edited) || edited.Face != "broad" || !edited.Scar {
		t.Fatalf("normalizing changed the legacy scar: %+v", edited)
	}
	edited.Face, edited.Scar, edited.FacialHair, edited.HairColor = "narrow", false, "beard", "blue"
	if !validAppearance(edited) || edited.HasScar() {
		t.Fatalf("could not edit face shape and scar independently: %+v", edited)
	}
	for _, bad := range []Appearance{
		{Face: "angular", Palette: "river"},
		{Face: "broad", FacialHair: "unknown", Palette: "river"},
		{Face: "broad", HairColor: "unknown", Palette: "river"},
	} {
		if validAppearance(bad) {
			t.Errorf("invalid appearance was accepted: %+v", bad)
		}
	}
}
