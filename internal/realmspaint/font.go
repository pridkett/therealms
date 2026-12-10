package realmspaint

import (
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
)

var fonts = sync.OnceValue(func() [2]*opentype.Font {
	var parsed [2]*opentype.Font
	for i, data := range [][]byte{goregular.TTF, gobold.TTF} {
		var err error
		parsed[i], err = opentype.Parse(data)
		if err != nil {
			panic(err)
		}
	}
	return parsed
})

// Face returns one of the shared frame typefaces. The caller owns the face.
func Face(pixels int, bold bool) font.Face {
	index := 0
	if bold {
		index = 1
	}
	face, err := opentype.NewFace(fonts()[index], &opentype.FaceOptions{
		Size: float64(pixels), DPI: 72, Hinting: font.HintingFull,
	})
	if err != nil {
		panic(err)
	}
	return face
}
