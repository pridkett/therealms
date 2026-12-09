package world

import "github.com/pridkett/therealms/internal/expedition"

const WestgateSite = "westgate-pump-house"

type ObservedMap struct {
	Site     string              `json:"site"`
	Revision int64               `json:"revision"`
	Origin   expedition.Point    `json:"origin"`
	Tiles    [][]expedition.Tile `json:"tiles"`
}

type ObservedEvent struct {
	ID string `json:"id"`
	expedition.Event
}

type EventBatch struct {
	Revision int64           `json:"revision"`
	Events   []ObservedEvent `json:"events"`
}

type ObservedEvents struct {
	Site     string       `json:"site"`
	Revision int64        `json:"snapshot_revision"`
	Next     int64        `json:"next_cursor"`
	More     bool         `json:"more"`
	Batches  []EventBatch `json:"batches"`
}
