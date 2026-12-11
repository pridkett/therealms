package pointer

import (
	"slices"
	"testing"
	"time"

	"github.com/pridkett/bbs-common/input"
	"github.com/pridkett/doorgames-common/door"
)

type queue struct{ keys []door.Key }

func (q *queue) KeyWithin(time.Duration) (door.Key, bool, error) {
	if len(q.keys) == 0 {
		return 0, false, nil
	}
	k := q.keys[0]
	q.keys = q.keys[1:]
	return k, true, nil
}

func (q *queue) Unget(k ...door.Key) { q.keys = append(slices.Clone(k), q.keys...) }

func hoverAt(col int) door.Key { return input.MouseKey(35, col, 4) }
func dragAt(col int) door.Key  { return input.MouseKey(32, col, 4) }

func TestLatestSkipsQueuedMovesOfTheSameKind(t *testing.T) {
	q := &queue{keys: []door.Key{hoverAt(2), hoverAt(3), dragAt(4), hoverAt(5)}}
	got, err := Latest(q, hoverAt(1))
	if err != nil || got != hoverAt(3) {
		t.Fatalf("Latest = %v, %v; want the hover at column 3", got, err)
	}
	if !slices.Equal(q.keys, []door.Key{dragAt(4), hoverAt(5)}) {
		t.Fatalf("remaining input = %v; the drag must be read next", q.keys)
	}
	got, _ = Latest(q, dragAt(4))
	if got != dragAt(4) || len(q.keys) != 1 {
		t.Fatalf("a lone drag became %v with %d keys left", got, len(q.keys))
	}
}

func TestLatestLeavesOtherKeysAlone(t *testing.T) {
	q := &queue{keys: []door.Key{hoverAt(2)}}
	if got, _ := Latest(q, 'A'); got != 'A' || len(q.keys) != 1 {
		t.Fatalf("Latest consumed input after a keystroke: %v", got)
	}
	if got, _ := Latest(q, input.MouseKey(0, 1, 1)); got != input.MouseKey(0, 1, 1) || len(q.keys) != 1 {
		t.Fatal("Latest consumed input after a click")
	}
}

func TestLatestStillRepaintsDuringEndlessMotion(t *testing.T) {
	q := &queue{}
	for i := range 500 {
		q.keys = append(q.keys, hoverAt(i%4000+1))
	}
	if _, err := Latest(q, hoverAt(1)); err != nil || len(q.keys) != 500-most {
		t.Fatalf("Latest read %d moves; want at most %d", 500-len(q.keys), most)
	}
}
