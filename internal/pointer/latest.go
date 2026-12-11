// Package pointer helps screens keep up with a moving mouse.
package pointer

import (
	"time"

	"github.com/pridkett/doorgames-common/door"
)

// settle is how long Latest waits for another queued move. Terminals report
// motion every few milliseconds, so this only catches events already in
// flight and adds no noticeable delay.
const settle = 2 * time.Millisecond

// most bounds how many queued moves one call skips, so a steady stream of
// motion still lets the screen repaint.
const most = 64

// Source is the part of a door session that Latest reads from.
type Source interface {
	KeyWithin(time.Duration) (door.Key, bool, error)
	Unget(...door.Key)
}

// Latest returns the newest of a run of pointer moves queued behind key.
//
// Each hover or drag report used to cost a full repaint, so a quick sweep
// across a map queued dozens of frames and the highlight trailed far behind
// the pointer. Only the last position of the run matters. Anything that is
// not the same kind of move is pushed back for the caller to read next.
func Latest(src Source, key door.Key) (door.Key, error) {
	kind := moveKind(key)
	if kind == notMove {
		return key, nil
	}
	for range most {
		next, ok, err := src.KeyWithin(settle)
		if err != nil {
			return 0, err
		}
		if !ok {
			return key, nil
		}
		if moveKind(next) != kind {
			src.Unget(next)
			return key, nil
		}
		key = next
	}
	return key, nil
}

type kind uint8

const (
	notMove kind = iota
	hover
	drag
)

func moveKind(k door.Key) kind {
	if _, _, ok := k.MouseHover(); ok {
		return hover
	}
	if _, _, ok := k.MouseDrag(); ok {
		return drag
	}
	return notMove
}
