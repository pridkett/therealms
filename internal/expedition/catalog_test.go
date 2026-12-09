package expedition

import (
	"bytes"
	"strings"
	"testing"
)

func TestContentChecksInstalledAssetsAndEngineBindings(t *testing.T) {
	pack, err := BuiltInContent()
	if err != nil {
		t.Fatal(err)
	}
	scene, err := New(ApproachGallery, 1, 13)
	if err != nil {
		t.Fatal(err)
	}
	if scene.PackVersion != pack.Version || scene.PackNamespace != pack.Namespace {
		t.Fatalf("new expedition did not pin pack %s@%s", pack.Namespace, pack.Version)
	}
	drake, ok := scene.Actor("mooring-drake")
	if !ok || drake.MaxHP != pack.Creatures["mooring-drake"].HP ||
		drake.MaxAP != pack.Creatures["mooring-drake"].AP {
		t.Fatalf("drake stats did not come from the pack: %+v", drake)
	}
	failures := []struct{ name, from, to, want string }{
		{"missing art", "portraits/mooring-drake-v1.png", "portraits/missing.png", `asset "drake-portrait"`},
		{"invalid action", `"action": "free_pin"`, `"action": "move"`, `interaction "locking-pin" has invalid action binding "move"`},
	}
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			bad := bytes.Replace(pumpHouseData, []byte(tc.from), []byte(tc.to), 1)
			if invalid, err := ValidateContent(bad); err == nil || invalid.Namespace != "" || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("validation = %+v, %v; expected %q and no pack", invalid, err, tc.want)
			}
			_, events, err := Apply(scene, Command{Kind: WedgeChain})
			if err != nil || len(events) != 1 || events[0].Text != pack.Features[ChainID].Text {
				t.Fatalf("active built-in definitions changed after validation: %+v, %v", events, err)
			}
		})
	}
}
