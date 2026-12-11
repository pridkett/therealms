package realmspaint

import (
	"github.com/pridkett/bbs-common/cells"
	"github.com/pridkett/bbs-common/wrap"
)

// Rows lays out the readable text under a raster in at most rows lines of
// width cells. When every line fits once word-wrapped, the reader gets the
// whole text, such as a report's full ending. Otherwise each line keeps one
// row, cut at the edge, so lines further down, such as the choices, stay.
func Rows(lines []string, width, rows int) []string {
	width = max(1, width)
	var wrapped []string
	for _, line := range lines {
		if line == "" {
			wrapped = append(wrapped, "")
			continue
		}
		wrapped = append(wrapped, wrap.Text(line, width)...)
	}
	if len(wrapped) <= rows {
		return wrapped
	}
	cut := make([]string, 0, min(rows, len(lines)))
	for _, line := range lines[:min(rows, len(lines))] {
		cut = append(cut, cells.Truncate(line, width, ""))
	}
	return cut
}
