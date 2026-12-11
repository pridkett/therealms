package expedition

import (
	"encoding/json"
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
		"missing site": func(raw map[string]any) {
			raw["sites"] = raw["sites"].([]any)[1:]
		},
		"unknown placeholder": func(raw map[string]any) {
			site(raw, TannerySite)["story"].(map[string]any)["slain"] = "{hero} wins."
		},
		"missing line": func(raw map[string]any) {
			delete(site(raw, TannerySite)["text"].(map[string]any), "troll_rose")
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
		"no troll in the tannery": func(raw map[string]any) {
			site(raw, TannerySite)["foes"].([]any)[0].(map[string]any)["kind"] = "apparition"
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
