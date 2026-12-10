package lobby

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/creack/pty"
	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/world"
)

func TestHostedThiefKeepsTheSameBattleIconIdentityWithEitherWeapon(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	scope := actorTestRuler(t, ctx, client)
	actorTestCompany(t, ctx, client, scope, nil)
	endActorTestSession(t, ctx, client, scope)

	term := openTerminal(t, client)
	output := term.waitFor(t, 0, firstLandingFrame)
	press := actorTestPress(t, term, &output)
	press("P", "Your rulers")
	press("1", "Continue with Renegade mailbox copies")
	press("N", "Found your company")
	press("A", "Choose a class")
	press("2", "Edit hero")
	press("N", "Hero name:")
	press("\x15Ilen\r", "Ilen / Thief")
	dagger := pressFounderFrame(t, term, &output, press, "I", "Battle icon / Ilen", image.Pt(640, 384))
	press("\r", "Edit hero")
	press("K", "Shortbow and lock tools")
	press("2", "Ilen / Thief")
	bow := pressFounderFrame(t, term, &output, press, "I", "Battle icon / Ilen", image.Pt(640, 384))

	if !differsInFounderPane(dagger, bow, image.Rect(95, 126, 318, 291)) {
		t.Fatal("selecting the shortbow did not change the miniature in its display frame")
	}

	press("\r", "Edit hero")
	press("S", "Found your company")
	press("C", "Confirm company?")
	press("Y", "Movement remaining:")
	leaveActorTestDoor(t, term, press)

	saved, err := client.Founder(ctx, reconnectActorTestRuler(t, ctx, client, scope))
	if err != nil || len(saved.Heroes) != 1 || saved.Heroes[0].Name != "Ilen" || saved.Heroes[0].Gear.Weapon.ID != "shortbow" {
		t.Fatalf("saved thief = %+v, %v", saved.Heroes, err)
	}

	entry, err := client.StartWestgate(ctx, world.WestgateStart{
		Scope: reconnectActorTestRuler(t, ctx, client, scope), CommandID: "field-thief-with-bow",
		UseCompany: true, Approach: expedition.ApproachLoading,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, actor := range entry.Scene.Actors {
		if actor.ID == saved.Heroes[0].ID && actor.Founder != nil && actor.Founder.Weapon.ID == "shortbow" && actor.Ammunition == 20 {
			return
		}
	}
	t.Fatal("the expedition company did not field Ilen with her bow and ammunition")
}

func TestHostedSlingerCostumesAndStillDrakeTellSurviveReplay(t *testing.T) {
	t.Setenv("RENEGADE_CONTEXT_JSON", `{"version":1,"board_id":"board","player_id":42,"alias":"Keeper","kitty_graphics":true}`)
	client, ctx := founderTestWorker(t)
	scope := actorTestRuler(t, ctx, client)
	actorTestCompany(t, ctx, client, scope, []founder.Class{founder.Fighter, founder.Thief, founder.Cleric, founder.Wizard, founder.Ranger})
	entry, err := client.StartWestgate(ctx, world.WestgateStart{
		Scope: scope, CommandID: "enter-with-five", UseCompany: true, Approach: expedition.ApproachLoading,
	})
	if err != nil {
		t.Fatal(err)
	}
	initial := slingerLooks(t, entry.Scene)
	index := slices.IndexFunc(entry.Scene.Actions, func(action expedition.Command) bool { return action.Kind == expedition.EndTurn })
	if index < 0 {
		t.Fatal("the company has no turn to advance")
	}
	order := world.WestgateOrder{
		Scope: scope, CommandID: "advance-these-actors", Revision: entry.Scene.Revision, Order: entry.Scene.Actions[index],
	}
	first, err := client.OrderWestgate(ctx, order)
	if err != nil || !reflect.DeepEqual(initial, slingerLooks(t, first.Scene)) {
		t.Fatalf("slinger costumes changed on the next turn: %v", err)
	}
	order.Scope = reconnectActorTestRuler(t, ctx, client, scope)
	replay, err := client.OrderWestgate(ctx, order)
	if err != nil || !reflect.DeepEqual(first, replay) {
		t.Fatalf("a new controller replayed the same order differently: %v", err)
	}
	endActorTestSession(t, ctx, client, order.Scope)

	term := openTerminal(t, client)
	if err := pty.Setsize(term.master, &pty.Winsize{Cols: 80, Rows: 43, X: 640, Y: 688}); err != nil {
		t.Fatal(err)
	}
	output := term.waitFor(t, 0, firstLandingFrame)
	press := actorTestPress(t, term, &output)
	press("P", "Your rulers")
	press("1", "Continue with Renegade mailbox copies")
	press("N", "Resume Westgate Pump House")
	start := len(output)
	press("W", "[E End turn]")
	initialMap := waitTacticalPNG(t, term, &output, start, "[E End turn]", image.Pt(640, 688))
	assertSlingerColors(t, initialMap, replay.Scene)
	start = len(output)
	turn := press("M", "[E End turn]")
	if !strings.Contains(turn, "Reduced motion on.") {
		t.Fatal("the door did not switch to reduced motion")
	}
	for i := 0; i < 14 && !strings.Contains(turn, "Drake shove aimed"); i++ {
		start = len(output)
		turn = press("E", "[E End turn]")
	}
	if !strings.Contains(turn, "Drake shove aimed") {
		t.Fatal("the drake did not telegraph a shove")
	}
	warning := waitTacticalPNG(t, term, &output, start, "[E End turn]", image.Pt(640, 688))
	press("Q", "Resume Westgate Pump House")
	leaveActorTestDoor(t, term, press)

	resumeScope := reconnectActorTestRuler(t, ctx, client, scope)
	resumed, err := client.Westgate(ctx, resumeScope)
	if err != nil || resumed.Threat == nil || !reflect.DeepEqual(slingerLooks(t, resumed), initial) {
		t.Fatalf("resumed encounter lost its saved threat or costume: %v", err)
	}
	assertStaticDrakeTell(t, warning, resumed)
	endActorTestSession(t, ctx, client, resumeScope)

	term = openTerminal(t, client)
	if err := pty.Setsize(term.master, &pty.Winsize{Cols: 80, Rows: 43, X: 640, Y: 688}); err != nil {
		t.Fatal(err)
	}
	output = term.waitFor(t, 0, firstLandingFrame)
	press = actorTestPress(t, term, &output)
	press("P", "Your rulers")
	press("1", "Resume Westgate Pump House")
	start = len(output)
	press("W", "[E End turn]")
	redrawn := waitTacticalPNG(t, term, &output, start, "[E End turn]", image.Pt(640, 688))
	assertStaticDrakeTell(t, redrawn, resumed)
	assertSlingerColors(t, redrawn, resumed)
	press("Q", "Resume Westgate Pump House")
	leaveActorTestDoor(t, term, press)
}

func actorTestRuler(t *testing.T, ctx context.Context, client *world.Client) world.Scope {
	t.Helper()
	owner := world.OwnerRef{WorldID: "westgate", OwnerID: world.BBSOwnerID("board", 42)}
	ruler, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: "actor-art-test", Name: "Millward"})
	if err != nil {
		t.Fatal(err)
	}
	return reconnectActorTestRuler(t, ctx, client, world.Scope{WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID})
}

func reconnectActorTestRuler(t *testing.T, ctx context.Context, client *world.Client, prior world.Scope) world.Scope {
	t.Helper()
	scope, err := client.StartSession(ctx, world.RulerRef{WorldID: prior.WorldID, OwnerID: prior.OwnerID, RulerID: prior.RulerID})
	if err != nil {
		t.Fatal(err)
	}
	return scope
}

func endActorTestSession(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope) {
	t.Helper()
	if err := client.EndSession(ctx, scope); err != nil {
		t.Fatal(err)
	}
}

func actorTestCompany(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, classes []founder.Class) {
	t.Helper()
	var company world.FounderState
	command := func(id string, order founder.Command) {
		t.Helper()
		receipt, err := client.OrderFounder(ctx, world.FounderOrder{Scope: scope, CommandID: id, Revision: company.Revision, Order: order})
		if err != nil {
			t.Fatal(err)
		}
		company = receipt.State
	}
	survey, err := client.SurveyFrontier(ctx, scope)
	if err != nil || len(survey.Sites) == 0 {
		t.Fatalf("no surveyed place to found the company: %v", err)
	}
	command("found-test-town", founder.Command{Kind: founder.ChooseTown, TownID: survey.Sites[0].ID})
	for _, class := range classes {
		command("draft-"+string(class), founder.Command{Kind: founder.BeginHero, Class: class})
		command("save-"+string(class), founder.Command{Kind: founder.SaveHero})
	}
	if len(classes) > 0 {
		command("confirm-test-company", founder.Command{Kind: founder.Confirm})
	}
}

func actorTestPress(t *testing.T, term *terminalHarness, output *string) func(string, string) string {
	t.Helper()
	return func(keys, want string) string {
		t.Helper()
		offset := len(*output)
		term.send(t, keys)
		*output = term.waitFor(t, offset, want)
		return (*output)[offset:]
	}
}

func leaveActorTestDoor(t *testing.T, term *terminalHarness, press func(string, string) string) {
	t.Helper()
	press("B", "Your rulers")
	term.send(t, "Q")
	term.waitExit(t)
}

var kittyPNGChunk = regexp.MustCompile("\x1b_G([^;\x1b]*);([A-Za-z0-9+/=]*)\x1b\\\\")

func uploadedPNG(t *testing.T, output string, size image.Point) image.Image {
	t.Helper()
	var encoded strings.Builder
	var found image.Image
	for _, match := range kittyPNGChunk.FindAllStringSubmatch(output, -1) {
		header, payload := match[1], match[2]
		if strings.HasPrefix(header, "a=t,") || strings.HasPrefix(header, "a=T,") {
			encoded.Reset()
		} else if encoded.Len() == 0 || (header != "m=0" && header != "m=1") {
			continue
		}
		encoded.WriteString(payload)
		if !strings.Contains(header, "m=0") {
			continue
		}
		data, err := base64.StdEncoding.DecodeString(encoded.String())
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Size() == size {
			found = img
		}
		encoded.Reset()
	}
	if found == nil {
		t.Fatalf("terminal did not upload a %v PNG", size)
	}
	return found
}

// A composed battle projects accessible text before transmitting the image.
func waitTacticalPNG(t *testing.T, term *terminalHarness, output *string, start int, marker string, size image.Point) image.Image {
	t.Helper()
	text := term.waitFor(t, start, marker)
	afterText := start + strings.Index(text[start:], marker) + len(marker)
	data := term.waitFor(t, afterText, "m=0;")
	final := afterText + strings.Index(data[afterText:], "m=0;") + len("m=0;")
	*output = term.waitFor(t, final, "\x1b\\")
	return uploadedPNG(t, (*output)[afterText:], size)
}

func slingerLooks(t *testing.T, scene world.WestgateScene) map[string]int {
	t.Helper()
	looks := make(map[string]int)
	for _, actor := range scene.Actors {
		if actor.Kind == "slinger" {
			looks[actor.ID] = actor.Appearance
		}
	}
	if len(looks) != 2 || looks["reed-slinger"] == looks["reed-slinger-2"] {
		t.Fatalf("expected two distinct slinger costumes: %v", looks)
	}
	return looks
}

func assertSlingerColors(t *testing.T, rendered image.Image, scene world.WestgateScene) {
	t.Helper()
	for _, actor := range scene.Actors {
		if actor.Kind != "slinger" {
			continue
		}
		coat := color.NRGBA{R: 0x42, G: 0x6e, B: 0x72, A: 255}
		if actor.Appearance&1 == 1 {
			coat = color.NRGBA{R: 0x8a, G: 0x55, B: 0x4b, A: 255}
		}
		found := false
		for y := 14; y < 23; y++ {
			for x := 8; x < 21; x++ {
				at := tacticalMapPixel(actor.At, x, y)
				found = found || color.NRGBAModel.Convert(rendered.At(at.X, at.Y)) == coat
			}
		}
		if !found {
			t.Fatalf("terminal artwork for %s lost its seeded coat color at %v", actor.ID, actor.At)
		}
	}
}

func assertStaticDrakeTell(t *testing.T, rendered image.Image, scene world.WestgateScene) {
	t.Helper()
	if scene.Threat == nil {
		t.Fatal("missing pending drake tell")
	}
	target := tacticalMapPixel(scene.Threat.At, 4, 4)
	if got := color.NRGBAModel.Convert(rendered.At(target.X, target.Y)); got != (color.NRGBA{R: 0xff, G: 0xd2, B: 0xaa, A: 255}) {
		t.Fatalf("terminal omitted the threat outline at %v: got %v", scene.Threat.At, got)
	}
	var at expedition.Point
	for _, actor := range scene.Actors {
		if actor.ID == scene.Threat.Actor {
			at = actor.At
			break
		}
	}
	if at == (expedition.Point{}) {
		t.Fatal("drake is missing from threatened scene")
	}
	var manifest struct {
		Columns int      `json:"atlas_columns"`
		Tiles   []string `json:"atlas_tiles"`
	}
	data, err := art.WestgateAssets.ReadFile("tiles/westgate-actors/pieces.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	data, err = art.WestgateAssets.ReadFile("tiles/westgate-actors/pieces.png")
	if err != nil {
		t.Fatal(err)
	}
	atlas, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"mooring-drake.body.windup-2", "mooring-drake.chain.windup-2"} {
		index := slices.Index(manifest.Tiles, key)
		if index < 0 {
			t.Fatalf("missing still layer %s", key)
		}
		x0, y0 := (index%manifest.Columns)*32, (index/manifest.Columns)*32
		isChain := strings.Contains(key, ".chain.")
		matched := false
		for y := 5; y < 19; y++ {
			for x := 3; x < 24; x++ {
				// Read a final-only shoulder pixel or a forward link of the taut chain.
				if (isChain && x > 7) || (!isChain && y > 9) {
					continue
				}
				want := color.NRGBAModel.Convert(atlas.At(x+x0, y+y0)).(color.NRGBA)
				point := tacticalMapPixel(at, x, y)
				got := color.NRGBAModel.Convert(rendered.At(point.X, point.Y))
				matched = matched || want.A == 255 && want == got
			}
		}
		if !matched {
			t.Fatalf("terminal omitted %s from the drake at %v", key, at)
		}
	}
}

func tacticalMapPixel(at expedition.Point, x, y int) image.Point {
	// The expanded 80×43 dashboard fits all 16×12 squares at a
	// 26-pixel scale and centers them inside the battlefield panel.
	const size = 26
	return image.Pt(25+(at.X-1)*size+(2*x+1)*size/64, 164+(at.Y-1)*size+(2*y+1)*size/64)
}
