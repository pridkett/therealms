package lobby

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/creack/pty"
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
	press("1", "Continue with Afterbaud mailbox copies")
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
	press("1", "Continue with Afterbaud mailbox copies")
	press("N", "Resume play")
	start := len(output)
	press("\r", "[E End turn]")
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
	press("1", "Resume play")
	start = len(output)
	press("\r", "[E End turn]")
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
		// Unchanged rows are not sent again; include what the screen shows.
		return (*output)[offset:] + "\n" + term.screenText()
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
	term.waitFor(t, start, marker)
	*output = term.waitUpload(t, start)
	// A screen still on show may upload once more and be taken down before
	// the board's own frame arrives; wait for the frame that stays.
	for range 3 {
		sent := term.output.String()[start:]
		upload := strings.LastIndex(sent, "\x1b_Ga=T,i=")
		if upload < 0 {
			break
		}
		id, _, _ := strings.Cut(sent[upload+len("\x1b_Ga=T,"):], ",")
		if !strings.Contains(sent[upload:], "\x1b_Ga=d,d=I,"+id+",") {
			break
		}
		*output = term.waitUpload(t, start+len(sent))
	}
	return term.screenPNG(t, start, size)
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

// assertSlingerColors checks each slinger is drawn on its square. Its coat,
// chosen by its seed, comes from the painted sheet's two colourways; the
// board's own tests check the seed picks the coat.
func assertSlingerColors(t *testing.T, rendered image.Image, scene world.WestgateScene) {
	t.Helper()
	for _, actor := range scene.Actors {
		if actor.Kind != "slinger" {
			continue
		}
		figure := 0
		for y := 8; y < 28; y++ {
			for x := 8; x < 24; x++ {
				at := tacticalMapPixel(actor.At, x, y)
				c := color.NRGBAModel.Convert(rendered.At(at.X, at.Y)).(color.NRGBA)
				// The painted coats are warm: reds above the board's greens and blues.
				if int(c.R) > int(c.B)+30 {
					figure++
				}
			}
		}
		if figure < 20 {
			t.Fatalf("terminal artwork for %s is missing from its square at %v", actor.ID, actor.At)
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
	// The drake stands in its painted tell pose; the board's tests check
	// the pose, so here it is enough that the square shows the beast.
	figure := 0
	for y := 4; y < 30; y++ {
		for x := 2; x < 30; x++ {
			point := tacticalMapPixel(at, x, y)
			c := color.NRGBAModel.Convert(rendered.At(point.X, point.Y)).(color.NRGBA)
			if int(c.B) > int(c.G)+8 && int(c.R)+int(c.G)+int(c.B) < 420 {
				figure++ // the drake's slate-blue hide
			}
		}
	}
	if figure < 20 {
		t.Fatalf("terminal omitted the drake at %v", at)
	}
}

func tacticalMapPixel(at expedition.Point, x, y int) image.Point {
	// The expanded 80×43 dashboard fits all 16×12 squares at a
	// 26-pixel scale and centers them inside the battlefield panel.
	const size = 26
	return image.Pt(25+(at.X-1)*size+(2*x+1)*size/64, 152+(at.Y-1)*size+(2*y+1)*size/64)
}
