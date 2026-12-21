package worker

import (
	"slices"
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
)

func TestTanneryShotFromBehindVats(t *testing.T) {
	s, err := expedition.NewSignature(expedition.TannerySite, expedition.SignatureNorth, nil, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	archer, ally := &s.Actors[0], &s.Actors[1]
	s.Active = archer.ID
	archer.Founder = &expedition.FounderLoadout{Weapon: founder.Weapon{Range: 6, AP: 3, Ammunition: "arrows"}}
	archer.AP, archer.Ammunition = 6, 2
	ally.At = expedition.Point{X: 3, Y: 5}
	for i := range s.Actors {
		if s.Actors[i].ID == "vat-troll" {
			s.Actors[i].At = expedition.Point{X: 4, Y: 6}
		}
	}
	check := func(want string, attack bool) {
		t.Helper()
		scene := projectScene(projectEncounter(s, 1, 50, nil))
		scene.compact(nil)
		has := slices.ContainsFunc(scene.Actions, func(c expedition.Command) bool { return c.Kind == expedition.Attack && c.Target == "vat-troll" })
		if has != attack {
			t.Fatalf("attack available = %t, want %t", has, attack)
		}
		if want == "" && len(scene.BlockedShots) == 0 {
			return
		}
		if len(scene.BlockedShots) != 1 || scene.BlockedShots[0].Target != "vat-troll" || want == "" || !strings.Contains(scene.BlockedShots[0].Reason, want) {
			t.Fatalf("blocked shots = %+v, want %q", scene.BlockedShots, want)
		}
	}
	for _, at := range []expedition.Point{{X: 4, Y: 3}, {X: 3, Y: 4}} {
		archer.At = at
		check("line of sight", false)
	}
	archer.At = expedition.Point{X: 2, Y: 5}
	check("", true)
	archer.Founder.Weapon.Range = 2
	archer.At = expedition.Point{X: 2, Y: 2}
	check("weapon range", false)
	archer.Founder.Weapon.Range = 6
	archer.At = expedition.Point{X: 2, Y: 5}
	archer.AP = 1
	check("action points", false)
	archer.Ammunition = 0
	check("ammunition", false)
	for i := range s.Actors {
		if s.Actors[i].ID == "vat-troll" {
			s.Actors[i].Concealed = true
		}
	}
	check("", false)
}
