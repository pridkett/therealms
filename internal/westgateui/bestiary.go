package westgateui

import (
	"bytes"
	"image"
	"image/png"
	"io/fs"

	"github.com/pridkett/therealms/art"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

// BestiaryArt is what the administration bestiary shows of an entry: its
// reference portrait, its battle icon standing and fallen, and where each
// came from, so it is plain which art is painted and which still awaits it.
type BestiaryArt struct {
	Portrait       image.Image // nil when none has been made
	PortraitSource string
	Standing       *image.RGBA
	Fallen         *image.RGBA
	Sheet          image.Image // the painted battle sheet, when there is one
	Poses          []BestiaryPose
	IconSource     string
}

// BestiaryScriptDrawn is the icon source of an entry still drawn by the old
// tile scripts.
const BestiaryScriptDrawn = "Script-drawn tile, awaiting a painted sheet"

// BestiaryComposed is the icon source of a person dressed from the heroes'
// parts.
const BestiaryComposed = "Composed from the heroes' parts"

// bestiaryArtID is the name an entry's art is filed under in art/bestiary.
func bestiaryArtID(e expedition.BestiaryEntry) string {
	switch e.ID {
	case "orchard-keeper":
		return "keeper-halwen"
	case "apparition":
		return "index-apparition"
	case "fen":
		return "fen-herald"
	}
	return e.ID
}

func readBestiary(name string) ([]byte, error) { return fs.ReadFile(art.BestiaryAssets, name) }

func bestiaryImage(name string) (image.Image, bool) {
	raw, err := fs.ReadFile(art.BestiaryAssets, name)
	if err != nil {
		return nil, false
	}
	img, err := png.Decode(bytes.NewReader(raw))
	return img, err == nil
}

// LoadBestiaryArt draws an entry's battle icons with its site's art and
// finds its portrait and sheet.
func LoadBestiaryArt(e expedition.BestiaryEntry, size int) (BestiaryArt, error) {
	var out BestiaryArt
	id := bestiaryArtID(e)
	for _, group := range []string{"creatures", "people"} {
		if img, ok := bestiaryImage("bestiary/" + group + "/" + id + "/portrait.png"); ok && out.Portrait == nil {
			out.Portrait, out.PortraitSource = img, "Painted reference"
		}
		if img, ok := bestiaryImage("bestiary/" + group + "/" + id + "/sheet.png"); ok && out.Sheet == nil {
			out.Sheet = img
		}
	}
	if out.Portrait == nil {
		if img, ok := bestiaryImage("references/" + id + "-v1.png"); ok {
			out.Portrait, out.PortraitSource = img, "Earlier painted portrait"
		} else {
			out.PortraitSource = "No portrait yet"
		}
	}
	assets, err := loadArt()
	if err == nil {
		switch {
		case e.Site == world.OrchardSite:
			assets, err = loadOrchardArt(assets)
		case e.Site != "westgate-pump-house":
			assets, err = loadSignatureArt(assets, e.Site)
		}
	}
	if err != nil {
		return out, err
	}
	scene := world.WestgateScene{Site: e.Site}
	standing := e.Actor
	standing.HP, standing.Escaped, standing.Concealed = max(1, standing.MaxHP), false, false
	fallen := standing
	fallen.HP = 0
	out.Standing = assets.figureTile(scene, standing, "", size)
	out.Fallen = assets.figureTile(scene, fallen, "", size)
	switch {
	case standing.Figure != nil:
		out.IconSource = BestiaryComposed
	case ambushActorSprite(assets.runners, standing) != nil:
		out.IconSource = "Painted roadside master"
	case out.Sheet != nil && creatureSheetID(standing) != "":
		out.IconSource = "Painted battle sheet"
	default:
		out.IconSource = BestiaryScriptDrawn
	}
	if id := creatureSheetID(standing); id != "" || ambushActorSprite(assets.runners, standing) != nil {
		if id == "" {
			id = standing.ID
		}
		for i, name := range []string{"Idle", "Breath", "Stride", "Tell", "Strike", "Hurt", "Fallen", "Special"} {
			if img := sheetPose(id, false, i); img != nil {
				out.Poses = append(out.Poses, BestiaryPose{Name: name, Image: img})
			}
		}
	}
	return out, nil
}

// BestiaryPose is one pose of a painted battle sheet.
type BestiaryPose struct {
	Name  string
	Image image.Image
}
