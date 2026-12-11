package westgateui

import (
	"crypto/sha256"
	"image"
	"image/draw"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/pridkett/bbs-common/kitty"
)

// The tactical board sends its figures and markers as sprites: squares cut
// from one sheet uploaded to the terminal, each placed over the board's
// image. A step along a route, an animation frame or a hover then moves or
// swaps a placement, a few dozen bytes, instead of redrawing the board.

// Stacking orders over the board image (z 0).
const (
	zGround int32 = 1 // fallen figures
	zFigure int32 = 2
	zWall   int32 = 3 // the raised top of a wall, over a figure standing behind it
	zAim    int32 = 4 // route dots, aim and threat, over the figures they cross
	zFocus  int32 = 5
	zEffect int32 = 6 // shots, strikes and spells, over everything
)

// sheetLimit caps how many squares a sheet keeps. A new sheet carries the
// previous sheet's squares while they fit, so a figure that changes back and
// forth, such as during an animation, does not upload a new sheet each time.
const sheetLimit = 64

// sprite is one square to show: art at a device pixel over the board.
type sprite struct {
	id  uint32 // placement ID, stable for the same figure or marker
	art *image.RGBA
	at  image.Point
	z   int32
	// clip, when set, is the screen area the sprite may show in: the part
	// outside it is cut from the placement's source.
	clip image.Rectangle
}

type spriteLayer struct {
	bank    kitty.Bank
	sheet   kitty.Sheet
	slots   map[[32]byte]int // square content → tile index in sheet
	squares []*image.RGBA    // the sheet's squares, by tile index
	keys    [][32]byte       // the content key of each square
	shown   map[uint32]kitty.Placement
	stale   bool // placements may have been erased; send them all again

	keyed map[*image.RGBA][32]byte // content keys of art already hashed

	loopShown map[uint32]kitty.Placement
	loopPNG   map[string][][]byte // encoded frames of each loop, by its key
	loopStale bool

	scaledShown map[uint32]kitty.Placement
	scaledPNG   map[string][]byte
	scaledStale bool
}

// key is art's content key. Art is never changed once drawn, so each
// drawing is hashed once.
func (l *spriteLayer) key(art *image.RGBA) [32]byte {
	if k, ok := l.keyed[art]; ok {
		return k
	}
	if l.keyed == nil || len(l.keyed) > 1024 {
		l.keyed = make(map[*image.RGBA][32]byte)
	}
	k := artKey(art)
	l.keyed[art] = k
	return k
}

func artKey(art *image.RGBA) [32]byte {
	h := sha256.New()
	h.Write(art.Pix)
	var size [8]byte
	b := art.Bounds().Size()
	size[0], size[1], size[2], size[3] = byte(b.X), byte(b.X>>8), byte(b.Y), byte(b.Y>>8)
	h.Write(size[:])
	var key [32]byte
	copy(key[:], h.Sum(nil))
	return key
}

// present shows exactly these sprites. warm is art about to be shown, such
// as the frames of a receipt's effects: it joins the sheet now, so the
// frames that follow place it without another upload. cell is the
// terminal's cell size in device pixels; the board image must map one image
// pixel to one device pixel. It returns the output to send, if any.
func (l *spriteLayer) present(sprites []sprite, warm []*image.RGBA, square int, cell image.Point) (string, error) {
	var out strings.Builder
	keys := make([][32]byte, len(sprites))
	missing := false
	for i, s := range sprites {
		keys[i] = l.key(s.art)
		if _, ok := l.slots[keys[i]]; !ok {
			missing = true
		}
	}
	all, allKeys := sprites, keys
	if len(warm) > 0 {
		all, allKeys = slices.Clone(sprites), slices.Clone(keys)
		for _, art := range warm {
			key := l.key(art)
			if _, ok := l.slots[key]; !ok {
				missing = true
			}
			all, allKeys = append(all, sprite{art: art}), append(allKeys, key)
		}
	}
	if len(all) > 0 && (missing || l.sheet.Tile != image.Pt(square, square)) {
		if err := l.rebuild(all, allKeys, square, &out); err != nil {
			return "", err
		}
	}
	next := make(map[uint32]kitty.Placement, len(sprites))
	for i, s := range sprites {
		at, source := s.at, image.Rect(0, 0, square, square)
		if !s.clip.Empty() {
			shown := source.Add(at).Intersect(s.clip)
			if shown.Empty() {
				continue
			}
			source, at = shown.Sub(at), shown.Min
		}
		where := l.sheet.Place(l.slots[keys[i]], kitty.Placement{PlacementID: s.id, Z: s.z,
			Col: at.X/cell.X + 1, Row: at.Y/cell.Y + 1, Offset: image.Pt(at.X%cell.X, at.Y%cell.Y)})
		where.Source = source.Add(where.Source.Min)
		next[s.id] = where
		old, was := l.shown[s.id]
		if was && old.ImageID != where.ImageID {
			out.WriteString(l.bank.Remove(old))
			was = false
		}
		if !was || old != where || l.stale {
			out.WriteString(l.bank.Place(where))
		}
	}
	for _, id := range slices.Sorted(maps.Keys(l.shown)) {
		if _, kept := next[id]; !kept {
			out.WriteString(l.bank.Remove(l.shown[id]))
		}
	}
	l.shown, l.stale = next, false
	return out.String(), nil
}

// rebuild uploads a sheet holding every square the sprites need, plus the
// previous sheet's squares while they fit.
func (l *spriteLayer) rebuild(sprites []sprite, keys [][32]byte, square int, out *strings.Builder) error {
	slots := make(map[[32]byte]int)
	var squares []*image.RGBA
	var order [][32]byte
	add := func(key [32]byte, art *image.RGBA) {
		if _, ok := slots[key]; !ok {
			slots[key] = len(squares)
			squares = append(squares, art)
			order = append(order, key)
		}
	}
	if l.sheet.Tile == image.Pt(square, square) {
		// Keep the earlier squares where they were, while they fit with
		// every square needed now.
		need := 0
		counted := make(map[[32]byte]bool)
		for i := range sprites {
			if _, ok := l.slots[keys[i]]; !ok && !counted[keys[i]] {
				counted[keys[i]] = true
				need++
			}
		}
		for i, key := range l.keys {
			if len(squares)+need >= sheetLimit {
				break
			}
			add(key, l.squares[i])
		}
	}
	for i, s := range sprites {
		add(keys[i], s.art)
	}
	columns := max(1, int(math.Ceil(math.Sqrt(float64(len(squares))))))
	rows := max(1, (len(squares)+columns-1)/columns)
	sheet := kitty.Sheet{Tile: image.Pt(square, square), Columns: columns}
	art := image.NewRGBA(image.Rect(0, 0, columns*square, rows*square))
	for i, s := range squares {
		draw.Draw(art, sheet.TileBounds(i), s, s.Bounds().Min, draw.Src)
	}
	data, err := pngBytes(art)
	if err != nil {
		return err
	}
	id, upload := l.bank.Ensure(data)
	out.WriteString(upload)
	// An earlier sheet stays in the bank, unplaced, until the bank needs
	// the room.
	sheet.ImageID = id
	l.sheet, l.slots, l.squares, l.keys = sheet, slots, squares, order
	return nil
}

// loop is a square of art the terminal plays by itself, over and over.
type loop struct {
	id     uint32
	key    string // names its drawings
	frames []*image.RGBA
	gap    time.Duration
	at     image.Point
	z      int32
}

// presentLoops shows exactly these loops. Each loop's drawings go up once as
// one animated image, which every square of that loop then shows; after
// that, the terminal plays them with nothing more on the line.
func (l *spriteLayer) presentLoops(loops []loop, cell image.Point) (string, error) {
	var out strings.Builder
	next := make(map[uint32]kitty.Placement, len(loops))
	for _, lp := range loops {
		pngs, ok := l.loopPNG[lp.key]
		if !ok {
			for _, f := range lp.frames {
				data, err := pngBytes(f)
				if err != nil {
					return "", err
				}
				pngs = append(pngs, data)
			}
			if l.loopPNG == nil {
				l.loopPNG = make(map[string][][]byte)
			}
			l.loopPNG[lp.key] = pngs
		}
		id, upload := l.bank.Ensure(pngs[0])
		if upload != "" {
			gap := max(1, int(lp.gap/time.Millisecond))
			out.WriteString(upload)
			for _, frame := range pngs[1:] {
				out.WriteString(kitty.AddFrame(id, gap, frame))
			}
			out.WriteString(kitty.SetFrameGap(id, 1, gap))
			out.WriteString(kitty.Animate(id, kitty.AnimationLoop, 0))
		}
		where := kitty.Placement{ImageID: id, PlacementID: lp.id, Z: lp.z, Col: lp.at.X/cell.X + 1, Row: lp.at.Y/cell.Y + 1,
			Offset: image.Pt(lp.at.X%cell.X, lp.at.Y%cell.Y)}
		next[lp.id] = where
		old, was := l.loopShown[lp.id]
		if was && old.ImageID != id {
			out.WriteString(l.bank.Remove(old))
			was = false
		}
		if !was || old != where || l.loopStale {
			out.WriteString(l.bank.Place(where))
		}
	}
	for _, id := range slices.Sorted(maps.Keys(l.loopShown)) {
		if _, kept := next[id]; !kept {
			out.WriteString(l.bank.Remove(l.loopShown[id]))
		}
	}
	l.loopShown, l.loopStale = next, false
	return out.String(), nil
}

// hide removes every sprite and loop and keeps the art for when they return.
func (l *spriteLayer) hide() string {
	var out strings.Builder
	for _, id := range slices.Sorted(maps.Keys(l.shown)) {
		out.WriteString(l.bank.Remove(l.shown[id]))
	}
	for _, id := range slices.Sorted(maps.Keys(l.loopShown)) {
		out.WriteString(l.bank.Remove(l.loopShown[id]))
	}
	for _, id := range slices.Sorted(maps.Keys(l.scaledShown)) {
		out.WriteString(l.bank.Remove(l.scaledShown[id]))
	}
	l.shown, l.loopShown, l.scaledShown = nil, nil, nil
	return out.String()
}

// cleared records a screen clear: the terminal dropped the placements and
// may have dropped the sheet with them.
func (l *spriteLayer) cleared() {
	_ = l.bank.ClearPlacements()
	l.bank.Lost()
	l.shown, l.sheet, l.slots, l.squares, l.keys, l.loopShown, l.scaledShown = nil, kitty.Sheet{}, nil, nil, nil, nil, nil
}

// disturbed records text written over the board, which on some clients
// erases images in those cells; the next present resends every placement.
func (l *spriteLayer) disturbed() { l.stale, l.loopStale, l.scaledStale = true, true, true }

// close frees every sheet before the board leaves the screen.
func (l *spriteLayer) close() string {
	out := l.bank.Reset()
	l.shown, l.sheet, l.slots, l.squares, l.keys, l.stale = nil, kitty.Sheet{}, nil, nil, nil, false
	l.loopShown, l.loopStale = nil, false
	l.scaledShown, l.scaledStale = nil, false
	return out
}
