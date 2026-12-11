package westgateui

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestFallenFiguresLieDownGreyed(t *testing.T) {
	standing := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 6; y < 30; y++ { // a tall red figure
		for x := 13; x < 19; x++ {
			standing.SetRGBA(x, y, color.RGBA{R: 220, G: 40, B: 30, A: 255})
		}
	}
	lying := fallen(standing, false)
	box := image.Rectangle{}
	for y := range 32 {
		for x := range 32 {
			c := lying.RGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			box = box.Union(image.Rect(x, y, x+1, y+1))
			if int(c.R)-int(c.G) > 40 {
				t.Fatalf("the fallen keep their colour at %d,%d: %v", x, y, c)
			}
		}
	}
	if box.Dx() != 24 || box.Dy() != 6 || box.Max.Y != 30 {
		t.Fatalf("the figure should lie along its feet's line: %v", box)
	}
}

func TestDeadFiguresAreLaidDownAndStill(t *testing.T) {
	_, _, b, _ := renderFirstPerson(t, false)
	b.port.Ctx.BaudRate = 0 // lively: the living breathe
	var dead expedition.Actor
	for i := range b.figureScene.Actors {
		if b.figureScene.Actors[i].ID == "brush-runner" {
			b.figureScene.Actors[i].HP = -10
			b.figureScene.Actors[i].Kind = "stray"
			b.figureScene.Actors[i].ID = "stray-1"
			dead = b.figureScene.Actors[i]
		}
	}
	if dead.Condition() != expedition.Dead {
		t.Fatalf("the test stray should be dead, not %v", dead.Condition())
	}
	if !b.assets.showsFallen(dead, nil, "") {
		t.Fatal("a dead stray has no fallen pose of its own and should be laid down")
	}
	start := time.Unix(1_700_000_000, 0)
	first, ok := b.billboard(dead, squareCentre(dead.At), start)
	if !ok {
		t.Fatal("the stray should be in view")
	}
	for ms := 0; ms < 4000; ms += 100 {
		s, _ := b.billboard(dead, squareCentre(dead.At), start.Add(time.Duration(ms)*time.Millisecond))
		if s.at != first.at {
			t.Fatalf("a dead figure moved at %dms: %v then %v", ms, first.at, s.at)
		}
	}
}

func orchardScene() world.WestgateScene {
	terrain := []string{
		"#############",
		"#..,.~~..,..#",
		"#...,..,..,.#",
		"#.....~.....#",
		"#..,..~...,.#",
		"#...,.~.,...#",
		"#,...,.,..,.#",
		"#..,..~.....#",
		"#############",
	}
	var scene world.WestgateScene
	for y := 1; y <= expedition.Height; y++ {
		var row []expedition.Tile
		for x := 1; x <= expedition.Width; x++ {
			tile := expedition.Tile{Kind: expedition.Wall, Opaque: true}
			if y <= len(terrain) && x <= len(terrain[y-1]) && terrain[y-1][x-1] != '#' {
				tile = expedition.Tile{Kind: expedition.Floor, Passable: terrain[y-1][x-1] != '~', Cost: 1}
			}
			row = append(row, tile)
		}
		scene.Tiles = append(scene.Tiles, row)
	}
	return scene
}

func TestCameraShowsTheWholeOrchard(t *testing.T) {
	scene := orchardScene()
	bounds := siteBounds(scene)
	if bounds != image.Rect(1, 1, 14, 10) {
		t.Fatalf("the orchard is 13×9 at the corner: %v", bounds)
	}
	// Nine rows of map, the cursor once at the south wall and now at the
	// top of a camera that had scrolled down past the orchard.
	camera := fitCamera(image.Rect(1, 4, 17, 13), bounds, expedition.Point{X: 6, Y: 4})
	if camera != image.Rect(1, 1, 17, 10) {
		t.Fatalf("all nine rows of the orchard fit and should show: %v", camera)
	}
	// A smaller map scrolls inside the orchard, and no further.
	small := image.Rect(1, 1, 9, 6)
	if got := fitCamera(small.Add(image.Pt(0, 6)), bounds, expedition.Point{X: 3, Y: 8}); got.Max.Y != 10 {
		t.Fatalf("the camera should stop at the orchard's south wall: %v", got)
	}
	if got := fitCamera(small, bounds, expedition.Point{X: 3, Y: 8}); got.Min.Y != 4 {
		t.Fatalf("the camera should follow the cursor south: %v", got)
	}
	if p := keepInSite(expedition.Point{X: 15, Y: 11}, bounds); p != (expedition.Point{X: 13, Y: 9}) {
		t.Fatalf("the cursor should stay in the orchard: %v", p)
	}
}

func TestWheelScrollsTheMapWithTheCursor(t *testing.T) {
	term := openSpriteTerminal(t)
	b := spriteBoard(t, term, false)
	b.data.Tiles = orchardScene().Tiles
	b.layout.camera = image.Rect(1, 1, 9, 6) // a small map over the 13×9 orchard
	b.focus = expedition.Point{X: 4, Y: 3}
	if err := b.scrollMap(1); err != nil {
		t.Fatal(err)
	}
	if b.layout.camera.Min.Y != 2 || b.focus.Y != 4 {
		t.Fatalf("a wheel step down should pan a row and carry the cursor: %v %v", b.layout.camera, b.focus)
	}
	for range 10 {
		_ = b.scrollMap(1)
	}
	if b.layout.camera.Max.Y != 10 {
		t.Fatalf("the wheel should stop at the orchard's edge: %v", b.layout.camera)
	}
	for range 10 {
		_ = b.scrollMap(-1)
	}
	if b.layout.camera.Min.Y != 1 {
		t.Fatalf("the wheel should reach the north wall: %v", b.layout.camera)
	}
}

func TestBirdsStayInsideTheMap(t *testing.T) {
	var l spriteLayer
	clip := image.Rect(100, 100, 500, 400)
	bird := sprite{id: spriteBird, art: birdArt("gull", 0, false, 40), at: image.Pt(80, 150), z: zSky, clip: clip}
	out, err := l.present([]sprite{bird}, nil, 40, image.Pt(10, 20))
	if err != nil {
		t.Fatal(err)
	}
	place := l.shown[spriteBird]
	if place.Col != 11 || place.Source.Dx() != 20 {
		t.Fatalf("a bird half over the left edge should show only its inner half: %+v", place)
	}
	bird.at = image.Pt(20, 150)
	out, _ = l.present([]sprite{bird}, nil, 40, image.Pt(10, 20))
	if _, shown := l.shown[spriteBird]; shown || !strings.Contains(out, "a=d") {
		t.Fatal("a bird outside the map should not show")
	}
	// First person: a sprite hanging over the view's edge is cut there.
	var s spriteLayer
	art := padded(birdArt("gull", 0, false, 64))
	out, _ = s.presentScaled([]scaledSprite{{id: 1, art: art, at: image.Rect(480, 120, 540, 180), name: "bird", clip: clip}}, image.Pt(10, 20), image.Pt(1000, 800))
	shownAt := s.scaledShown[1]
	if strings.Contains(out, ",c=") || (shownAt.Col-1)*10+shownAt.Offset.X != 480 {
		t.Fatalf("a scaled sprite over the edge should be cut and drawn here: %+v", shownAt)
	}
}
