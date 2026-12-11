package expedition

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func editedPack(t *testing.T, edit func(map[string]any)) []byte {
	t.Helper()
	var raw map[string]any
	if err := json.Unmarshal(signatureData, &raw); err != nil {
		t.Fatal(err)
	}
	edit(raw)
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func site(raw map[string]any, id string) map[string]any {
	for _, s := range raw["sites"].([]any) {
		if s.(map[string]any)["id"] == id {
			return s.(map[string]any)
		}
	}
	return nil
}

func TestSignaturePackRewordsAnEncounterWithoutTheProgram(t *testing.T) {
	data := editedPack(t, func(raw map[string]any) {
		raw["version"] = "2.0.0"
		tannery := site(raw, TannerySite)
		tannery["name"] = "Old Tannery"
		tannery["story"].(map[string]any)["fled"] = "{who} runs for the river."
		tannery["crew"].([]any)[0].(map[string]any)["name"] = "Stella"
	})
	pack, err := LoadSignaturePack(data)
	if err != nil {
		t.Fatal(err)
	}
	state, err := NewSignatureFrom(pack, TannerySite, SignatureSouth, nil, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	// The started encounter keeps its own copy through a save.
	saved, _ := json.Marshal(state)
	var loaded State
	if err := json.Unmarshal(saved, &loaded); err != nil {
		t.Fatal(err)
	}
	b := battle{state: loaded}
	stella := b.actor("sella")
	stella.Crew, stella.Escaped = Safe, true
	b.finishSignatureIfDone()
	result := b.state.Result
	if result == nil || result.Headline != "Old Tannery: mission complete" || result.Story[0] != "Stella runs for the river." {
		t.Fatalf("the edited pack did not tell the ending: %+v", result)
	}
	if loaded.PackVersion != "2.0.0" {
		t.Fatalf("the encounter should record its pack version: %q", loaded.PackVersion)
	}
}

func TestSignaturePackRefusesBrokenSites(t *testing.T) {
	for name, edit := range map[string]func(map[string]any){
		"missing ambush": func(raw map[string]any) {
			sites := raw["sites"].([]any)
			raw["sites"] = sites[:len(sites)-1]
		},
		"unknown placeholder": func(raw map[string]any) {
			site(raw, TannerySite)["story"].(map[string]any)["slain"] = "{hero} wins."
		},
		"missing trait line": func(raw map[string]any) {
			delete(site(raw, TannerySite)["text"].(map[string]any), "rise")
		},
		"figure in a wall": func(raw map[string]any) {
			site(raw, TannerySite)["crew"].([]any)[0].(map[string]any)["at"] = map[string]any{"x": 1, "y": 1}
		},
		"walled-off rescue": func(raw map[string]any) {
			terrain := site(raw, FerrySite)["terrain"].([]any)
			for y := 1; y < len(terrain)-1; y++ {
				row := []byte(terrain[y].(string))
				row[10] = '#'
				terrain[y] = string(row)
			}
		},
		"unknown creature": func(raw map[string]any) {
			site(raw, TannerySite)["foes"].([]any)[0].(map[string]any)["kind"] = "goblin"
		},
		"unknown trait": func(raw map[string]any) {
			site(raw, TannerySite)["foes"].([]any)[0].(map[string]any)["traits"] = []any{"flies"}
		},
		"unknown look": func(raw map[string]any) {
			site(raw, TannerySite)["look"] = "swamp"
		},
		"unknown briefing picture": func(raw map[string]any) {
			site(raw, TannerySite)["briefing"] = "teapot"
		},
		"reserved site ID": func(raw map[string]any) {
			site(raw, TannerySite)["id"] = "drowned-orchard"
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := LoadSignaturePack(editedPack(t, edit)); err == nil {
				t.Fatal("the pack should be refused")
			}
		})
	}
}

func TestSignatureRiseCarriesANoticeTitle(t *testing.T) {
	state, err := NewSignature(TannerySite, SignatureSouth, nil, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	b := battle{state: state}
	troll, hero := b.actor("vat-troll"), b.actor(state.Active)
	b.damage(hero.ID, troll, troll.HP, "hit")
	b.state.Round++
	b.signatureRise(troll)
	for _, event := range b.events {
		if event.Kind == "troll_rose" && event.Title == "The vat troll rises" && strings.Contains(event.Text, "same beast") {
			return
		}
	}
	t.Fatalf("the rise should carry its notice: %+v", b.events)
}

func TestSignaturePackAddsANewSiteWithoutTheProgram(t *testing.T) {
	data := editedPack(t, func(raw map[string]any) {
		raw["version"] = "2.1.0"
		var cellar map[string]any
		blob, _ := json.Marshal(site(raw, TannerySite))
		_ = json.Unmarshal(blob, &cellar)
		cellar["id"], cellar["name"], cellar["hex"], cellar["look"] = "mill-cellar", "Mill Cellar", []any{0, 2}, "archive"
		// Two foes that rise, and a dragon's breath, in one room.
		foes := cellar["foes"].([]any)
		second := map[string]any{"id": "cellar-wyrm", "name": "Cellar wyrm", "kind": "sunbreak-dragon",
			"at": map[string]any{"x": 13, "y": 3}, "hp": 9, "defense": 11, "ap": 4, "xp": 50, "traits": []any{"breath"}}
		cellar["foes"] = append(foes, second)
		text := cellar["text"].(map[string]any)
		text["breath_windup"], text["breath_hit"], text["breath_missed"] = "It inhales.", "{name} is scorched.", "It misses."
		raw["sites"] = append(raw["sites"].([]any), cellar)
	})
	pack, err := LoadSignaturePack(data)
	if err != nil {
		t.Fatal(err)
	}
	found, ok := pack.Site("mill-cellar")
	if !ok || found.Hex != [2]int{0, 2} || found.Name != "Mill Cellar" {
		t.Fatalf("the new site is missing: %+v", found)
	}
	state, err := NewSignatureFrom(pack, "mill-cellar", SignatureNorth, nil, 1, 5)
	if err != nil {
		t.Fatal(err)
	}
	b := battle{state: state}
	troll, hero := b.actor("vat-troll"), b.actor(state.Active)
	b.damage(hero.ID, troll, troll.HP, "hit")
	if b.state.Signature.RevivalRound == 0 {
		t.Fatal("a foe with rises-once should be due to rise in any site")
	}
	if !b.state.Signature.layout().has("cellar-wyrm", Breath) {
		t.Fatal("the wyrm should breathe")
	}
}

func TestSignatureVersionOnePacksStillLoad(t *testing.T) {
	data, err := os.ReadFile("testdata/signature-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	pack, err := LoadSignaturePack(data)
	if err != nil {
		t.Fatal(err)
	}
	tannery, _ := pack.layout(TannerySite)
	if tannery.Hex != [2]int{1, 0} || !tannery.has("vat-troll", RisesOnce) || tannery.Text["rise"] == "" {
		t.Fatalf("the version 1 tannery lost its behaviour: %+v", tannery)
	}
}
