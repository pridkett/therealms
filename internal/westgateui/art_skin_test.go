package westgateui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/artpack"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/worker"
	"github.com/pridkett/therealms/world"
)

func TestWestgateArtSurvivesInstallAndReconnect(t *testing.T) {
	// Keep the Unix socket short on macOS.
	dir, err := os.MkdirTemp("/tmp", "rlm-art-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	config := worker.Config{WorldID: "westgate", Database: filepath.Join(dir, "world.db"), Socket: filepath.Join(dir, "world.sock")}
	client, stop := startArtWorld(t, config)
	ctx := t.Context()
	oldRef, before := enterArtCompany(t, client, config.WorldID, "first-owner")
	if before.ArtRevision != world.BuiltinArtRevision {
		t.Fatalf("first scene uses %s", before.ArtRevision)
	}
	oldImage := renderArtScene(t, client, config.WorldID, before)

	skin, err := artpack.ReadManifest("../../examples/art-packs/copper-river/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	portrait := image.NewRGBA(image.Rect(0, 0, 320, 200))
	portrait.SetRGBA(160, 100, color.RGBA{R: 166, G: 98, B: 44, A: 255})
	portraitPNG, err := pngBytes(portrait)
	if err != nil {
		t.Fatal(err)
	}
	skin.Assets = append(skin.Assets, world.ArtAsset{
		ID: "portrait.reed-slinger", PNG: portraitPNG, Origin: "Test portrait", PermittedUse: "Test",
	})
	installed, err := client.InstallArt(ctx, config.WorldID, skin)
	if err != nil || installed.Revision == world.BuiltinArtRevision || installed.AssetCount != len(skin.Assets) {
		t.Fatalf("install skin = %+v, %v", installed, err)
	}
	bad := skin
	bad.Assets = slices.Clone(skin.Assets)
	bad.Assets[0].ID = "actor.nonexistent"
	_, err = client.InstallArt(ctx, config.WorldID, bad)
	requireArtError(t, err, "art_invalid")
	bad.Assets[0] = skin.Assets[0]
	bad.Assets[0].Origin += " changed source"
	_, err = client.InstallArt(ctx, config.WorldID, bad)
	requireArtError(t, err, "art_version_conflict")
	if active, err := client.ArtStatus(ctx, config.WorldID); err != nil || active != installed {
		t.Fatalf("rejected pack replaced active skin: %+v, %v", active, err)
	}

	newRef, after := enterArtCompany(t, client, config.WorldID, "second-owner")
	if after.ArtRevision != installed.Revision {
		t.Fatalf("new scene uses %s, want %s", after.ArtRevision, installed.Revision)
	}
	newImage := renderArtScene(t, client, config.WorldID, after)
	floor := tileOffset(image.Rect(1, 1, 17, 13), expedition.Point{X: 8, Y: 4}).Add(image.Pt(16, 16))
	if oldImage.At(floor.X, floor.Y) == newImage.At(floor.X, floor.Y) {
		t.Fatal("new scene did not paint the replacement floor")
	}
	checkHeroArt(t, client, config.WorldID, after, portraitPNG)

	if reset, err := client.UseBuiltinArt(ctx, config.WorldID); err != nil || reset.Revision != world.BuiltinArtRevision {
		t.Fatalf("restore builtin = %+v, %v", reset, err)
	}
	stop()
	restarted, _ := startArtWorld(t, config)
	for _, saved := range []struct {
		ref   world.RulerRef
		scene world.WestgateScene
		image *image.RGBA
	}{{oldRef, before, oldImage}, {newRef, after, newImage}} {
		scope, err := restarted.StartSession(ctx, saved.ref)
		if err != nil {
			t.Fatal(err)
		}
		resumed, err := restarted.Westgate(ctx, scope)
		if err != nil || resumed.ArtRevision != saved.scene.ArtRevision {
			t.Fatalf("resume art = %s, %v; want %s", resumed.ArtRevision, err, saved.scene.ArtRevision)
		}
		redrawn := renderArtScene(t, restarted, config.WorldID, resumed)
		if !bytes.Equal(redrawn.Pix, saved.image.Pix) {
			t.Fatal("reconnect changed the rendered scene, an individual palette, or visible gear")
		}
		if resumed.ArtRevision == installed.Revision {
			checkHeroArt(t, restarted, config.WorldID, resumed, portraitPNG)
		}
	}
}

func enterArtCompany(t *testing.T, client *world.Client, worldID, owner string) (world.RulerRef, world.WestgateScene) {
	t.Helper()
	ctx := t.Context()
	ruler, err := client.CreateRuler(ctx, world.CreateRuler{
		OwnerRef: world.OwnerRef{WorldID: worldID, OwnerID: owner}, RequestID: "found", Name: "Art ruler",
	})
	if err != nil {
		t.Fatal(err)
	}
	ref := world.RulerRef{WorldID: worldID, OwnerID: owner, RulerID: ruler.ID}
	scope, err := client.StartSession(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	var company world.FounderState
	order := func(command founder.Command) {
		t.Helper()
		receipt, err := client.OrderFounder(ctx, world.FounderOrder{
			Scope: scope, Revision: company.Revision, CommandID: string(command.Kind), Order: command,
		})
		if err != nil {
			t.Fatal(err)
		}
		company = receipt.State
	}
	survey, err := client.SurveyFrontier(t.Context(), scope)
	if err != nil || len(survey.Sites) == 0 {
		t.Fatalf("no settlement available for artwork fixture: %v", err)
	}
	order(founder.Command{Kind: founder.ChooseTown, TownID: survey.Sites[0].ID})
	order(founder.Command{Kind: founder.BeginHero, Class: founder.Ranger})
	draft := *company.Pending
	draft.Gender = founder.Male
	order(founder.Command{Kind: founder.UpdateDraft, Draft: &draft})
	order(founder.Command{Kind: founder.SaveHero})
	order(founder.Command{Kind: founder.Confirm})
	order(founder.Command{Kind: founder.ChangeAppearance, HeroID: company.Heroes[0].ID,
		Appearance: &founder.Appearance{Face: "scarred", Palette: "ember"}})
	entry, err := client.StartWestgate(ctx, world.WestgateStart{
		Scope: scope, CommandID: "start-westgate", Approach: expedition.ApproachLoading, UseCompany: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return ref, entry.Scene
}

func checkHeroArt(t *testing.T, client *world.Client, worldID string, scene world.WestgateScene, portraitPNG []byte) {
	t.Helper()
	assets, err := loadSceneArt(t.Context(), client, worldID, scene.ArtRevision)
	if err != nil {
		t.Fatal(err)
	}
	if actual, err := assets.portrait("slinger"); err != nil || !bytes.Equal(actual, portraitPNG) {
		t.Fatalf("slinger inspection did not select the pinned portrait: %v", err)
	}
	for _, actor := range scene.Actors {
		if actor.Founder == nil {
			continue
		}
		look := actor.Founder
		if look.Gender != founder.Male || look.Weapon.ID != "shortbow" ||
			look.Appearance.Palette != "ember" || look.Appearance.Face != "scarred" {
			t.Fatalf("scene lost the chosen loadout: %+v", look)
		}
		portrait := founder.VisualIdentity{Class: founder.Ranger, Ancestry: look.Ancestry, Gender: look.Gender,
			KitID: look.KitID, WeaponID: look.Weapon.ID, Appearance: look.Appearance}
		male := founderIdentitySprite(assets.pieces, assets.actorSpecs, portrait)
		portrait.Gender = founder.Female
		female := founderIdentitySprite(assets.pieces, assets.actorSpecs, portrait)
		if bytes.Equal(male.Pix, female.Pix) || male.RGBAAt(29, 14) != female.RGBAAt(29, 14) {
			t.Fatal("battle figure did not retain the chosen gender and equipment")
		}
		withBow := founderSprite(assets.pieces, assets.actorSpecs, founder.Ranger, look.KitID, look.Weapon.ID, look.Appearance)
		forest := founderSprite(assets.pieces, assets.actorSpecs, founder.Ranger, look.KitID, look.Weapon.ID,
			founder.Appearance{Palette: "forest", Face: look.Appearance.Face})
		withDagger := founderSprite(assets.pieces, assets.actorSpecs, founder.Ranger, look.KitID, "dagger", look.Appearance)
		if bytes.Equal(withBow.Pix, forest.Pix) {
			t.Fatal("replaced bow body lost its dyeable costume")
		}
		if withBow.RGBAAt(29, 14) != forest.RGBAAt(29, 14) || withBow.RGBAAt(29, 14) == withDagger.RGBAAt(29, 14) {
			t.Fatal("equipment and costume paint are not independent")
		}
		return
	}
	t.Fatal("scene contains no founder")
}

func renderArtScene(t *testing.T, client *world.Client, worldID string, scene world.WestgateScene) *image.RGBA {
	t.Helper()
	art, err := loadSceneArt(t.Context(), client, worldID, scene.ArtRevision)
	if err != nil {
		t.Fatal(err)
	}
	return art.scene(scene, image.Rect(1, 1, 17, 13), nil)
}

func startArtWorld(t *testing.T, config worker.Config) (*world.Client, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx, config) }()
	client := world.NewClient(config.Socket)
	stop := sync.OnceFunc(func() {
		client.Close()
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(stop)
	for {
		status, err := client.Status(ctx, config.WorldID)
		if err == nil && status.WorldID == config.WorldID {
			return client, stop
		}
		select {
		case <-ctx.Done():
			t.Fatalf("world did not start: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func requireArtError(t *testing.T, err error, code string) {
	t.Helper()
	var remote *world.RemoteError
	if !errors.As(err, &remote) || remote.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
}
