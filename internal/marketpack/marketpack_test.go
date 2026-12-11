package marketpack

import (
	"strings"
	"testing"
)

func TestBuiltinLoads(t *testing.T) {
	pack, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	if pack.Markets["old-march-market"].Factor == "" || pack.Ford.Reporter == "" {
		t.Fatalf("builtin pack is missing its people: %+v", pack.Markets)
	}
}

func TestWagonNamesAreStable(t *testing.T) {
	pack := MustBuiltin()
	if pack.WagonName(1) != pack.WagonNames[0] || pack.WagonName(1) != pack.WagonName(1) {
		t.Fatal("wagon names must follow the serial number")
	}
	lap := pack.WagonName(int64(len(pack.WagonNames)) + 1)
	if lap != pack.WagonNames[0]+" II" {
		t.Fatalf("second wagon of a name = %q", lap)
	}
	if pack.WagonName(0) != "" {
		t.Fatal("serial zero has no name")
	}
}

func TestHubsCycle(t *testing.T) {
	pack := MustBuiltin()
	if got := pack.Hub(2, "timber"); got.Specialty != "timber" || got.Factor == "" {
		t.Fatalf("March Market 2 factor = %+v", got)
	}
	if pack.Hub(5, "timber").Factor != pack.Hub(2, "timber").Factor {
		t.Fatal("a pack with one timber factor gives every timber hub that factor")
	}
	if pack.Hub(1, "timber").Factor != "" {
		t.Fatal("Old March is not a generated hub")
	}
}

func TestLoadRejectsIncompletePacks(t *testing.T) {
	for _, broken := range []string{
		strings.Replace(string(builtinData), `"wagon_names": [`, `"wagon_names": [], "x": [`, 1),
		strings.Replace(string(builtinData), `"Hesper Marl, a carter who lost her own load there"`, `""`, 1),
		strings.Replace(string(builtinData), `"specialty": "timber"`, `"specialty": "stone"`, 1),
		strings.Replace(string(builtinData), Schema, "realms.market-pack.v0", 1),
	} {
		if _, err := Load([]byte(broken)); err == nil {
			t.Errorf("loaded a broken pack")
		}
	}
}

func TestFill(t *testing.T) {
	got := Fill("{project} calls for {need} stone; your stores hold {have}.", "project", "Temple infirmary", "need", "6", "have", "8")
	if got != "Temple infirmary calls for 6 stone; your stores hold 8." {
		t.Fatal(got)
	}
}
