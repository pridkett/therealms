package worker

import (
	"github.com/pridkett/therealms/internal/travel"
	"github.com/pridkett/therealms/world"
)

// Westgate records display property labels and one total per mission.
// Neither the equipment's cycle nor the site's reset clocks are shown.
type mcpSiteRecords struct {
	CrossingOpen *bool         `json:"crossing_open,omitempty"`
	LockerOpened bool          `json:"locker_opened,omitempty"`
	Property     []mcpProperty `json:"property"`
	Claims       []mcpClaim    `json:"mission_claims"`
}

type mcpProperty struct {
	Item      string `json:"item_definition"`
	Recovered bool   `json:"recovered"`
}

type mcpClaim struct {
	BoardDay     string `json:"board_day"`
	FirstFreight bool   `json:"first_freight"`
	MissionXP    int    `json:"mission_xp"`
}

func projectRecords(status world.WestgateSiteStatus) mcpSiteRecords {
	out := mcpSiteRecords{Property: []mcpProperty{}, Claims: []mcpClaim{}}
	if status.Cycle != 0 {
		out.CrossingOpen = &status.CrossingOpen
		out.LockerOpened = status.LockerOpened
	}
	for _, item := range status.Property {
		out.Property = append(out.Property, mcpProperty{Item: item.Item, Recovered: item.Recovered})
	}
	for _, claim := range status.Claims {
		entry := mcpClaim{BoardDay: claim.BoardDay, FirstFreight: claim.FirstFreight}
		for _, award := range claim.Awards {
			entry.MissionXP += award.MissionXP
		}
		out.Claims = append(out.Claims, entry)
	}
	return out
}

// Keep mission ranking inputs out of the offer and past mission rows.
type mcpMissionBoard struct {
	Offers []mcpOffer   `json:"offers"`
	Recent []mcpHistory `json:"recent"`
}

type mcpHistory struct {
	Title  string `json:"title"`
	Status string `json:"status"`
}

type mcpOffer struct {
	ID           string     `json:"id"`
	Title        string     `json:"title"`
	Status       string     `json:"status"`
	At           travel.Hex `json:"at"`
	Patron       string     `json:"patron"`
	Rumor        string     `json:"rumor"`
	Objective    string     `json:"objective"`
	Approaches   []string   `json:"approaches,omitempty"`
	Reward       string     `json:"reward"`
	Availability string     `json:"availability"`
}

func projectOffer(session string, v world.MissionEntry) mcpOffer {
	return mcpOffer{ID: selectionRef(session, "mission", 0, v.ID), Title: v.Title, Status: v.Status, At: v.At, Patron: v.Patron, Rumor: v.Rumor,
		Objective: v.Objective, Approaches: v.Approaches, Reward: v.Reward, Availability: v.Availability}
}

func projectBoard(session string, board world.MissionBoard) mcpMissionBoard {
	out := mcpMissionBoard{Offers: []mcpOffer{}, Recent: []mcpHistory{}}
	for _, v := range board.Offers {
		out.Offers = append(out.Offers, projectOffer(session, v))
	}
	for _, v := range board.Recent {
		out.Recent = append(out.Recent, mcpHistory{Title: v.Title, Status: v.Status})
	}
	return out
}
