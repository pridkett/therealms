package worker

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/pridkett/therealms/internal/founder"
	"github.com/pridkett/therealms/internal/frontier"
	"github.com/pridkett/therealms/internal/temple"
	"github.com/pridkett/therealms/world"
)

var (
	errNoTemple    = errors.New("travel to your home temple, an allied temple, or a public temple before requesting treatment")
	errTemplePrice = errors.New("the company cannot pay for that treatment")
)

type templeAdmission struct {
	visitor founder.State
	host    world.PublicRuler
	name    string
	rites   []string
}

func templeAt(ctx context.Context, tx *sql.Tx, scope world.Scope, target string) (templeAdmission, error) {
	if target == "" {
		target = scope.RulerID
	}
	if target == world.LanternAbbey || target == world.LocalTemple {
		admission, found, err := publicTempleAt(ctx, tx, scope, target)
		if found || err != nil {
			return admission, err
		}
	}
	var origin string
	var err error
	if target == world.LocalTemple {
		location, locErr := loadLocation(ctx, tx, scope)
		if locErr != nil {
			return templeAdmission{}, locErr
		}
		origin, err = localTownOrigin(ctx, tx, scope, location)
		if err == nil && origin == "" {
			return templeAdmission{}, errNoTemple
		}
	} else {
		origin, err = homeOrigin(ctx, tx, scope.WorldID, target)
	}
	if err != nil {
		return templeAdmission{}, err
	}
	access, err := townAccess(ctx, tx, scope, origin)
	if err != nil {
		return templeAdmission{}, err
	}
	if !access.Temple {
		return templeAdmission{}, errNoTemple
	}
	visitor, err := founder.Load(ctx, tx, founderRuler(scope))
	if err != nil {
		return templeAdmission{}, err
	}
	host, err := founder.Load(ctx, tx, founder.Key{WorldID: scope.WorldID, RulerID: origin})
	if err != nil {
		return templeAdmission{}, err
	}
	if !visitor.Confirmed || host.Town == nil {
		return templeAdmission{}, errNoTemple
	}
	return templeAdmission{visitor: visitor, host: access.Host, name: host.Town.Name, rites: host.Town.Services}, nil
}

func publicTempleAt(ctx context.Context, tx *sql.Tx, scope world.Scope, target string) (templeAdmission, bool, error) {
	location, err := loadLocation(ctx, tx, scope)
	if err != nil {
		return templeAdmission{}, false, err
	}
	if location.Interior != "" || (target == world.LanternAbbey && location.Hex.At != frontier.Temple) {
		return templeAdmission{}, false, errNoTemple
	}
	region, err := loadRegion(ctx, tx, scope.WorldID)
	if err != nil {
		return templeAdmission{}, false, err
	}
	tile := region.At(location.Hex.At)
	if tile.Service != "temple" {
		return templeAdmission{}, false, nil
	}
	visitor, err := founder.Load(ctx, tx, founderRuler(scope))
	if err != nil {
		return templeAdmission{}, true, err
	}
	if !visitor.Confirmed {
		return templeAdmission{}, true, errNoTemple
	}
	id := location.Hex.ID
	if tile.At == frontier.Temple {
		id = world.LanternAbbey
	}
	return templeAdmission{visitor: visitor, host: world.PublicRuler{ID: id, Name: tile.Landmark},
		name: tile.Landmark, rites: []string{"temple"}}, true, nil
}

func (a templeAdmission) view() world.TempleView {
	view := world.TempleView{Host: a.host, Town: a.name, Purse: a.visitor.Purse, Revision: a.visitor.Revision,
		Patients: make([]temple.Option, 0, len(a.visitor.Heroes))}
	for _, hero := range a.visitor.Heroes {
		view.Patients = append(view.Patients, temple.Quote(hero, a.rites))
	}
	return view
}

func (s *store) templeView(ctx context.Context, query world.RulerQueryScope) (world.TempleView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return world.TempleView{}, err
	}
	defer tx.Rollback()
	if err := s.resolveSession(ctx, tx, &query.Scope, true); err != nil {
		return world.TempleView{}, err
	}
	admit, err := templeAt(ctx, tx, query.Scope, query.Target)
	if err != nil {
		return world.TempleView{}, err
	}
	return admit.view(), tx.Commit()
}

func (s *store) orderTemple(ctx context.Context, in world.TempleOrder) (world.TempleReceipt, error) {
	payload := struct {
		world.TempleOrder
		Family string `json:"family"`
	}{in, "temple"}
	return commitGameCommand(ctx, s, in.Scope, in.CommandID, payload,
		func(tx *sql.Tx, scope world.Scope) (world.TempleReceipt, error) {
			admit, err := templeAt(ctx, tx, scope, in.Target)
			if err != nil {
				return world.TempleReceipt{}, err
			}
			if admit.visitor.Revision != in.Revision {
				return world.TempleReceipt{}, founder.ErrRevision
			}
			index := slices.IndexFunc(admit.visitor.Heroes, func(hero founder.Hero) bool { return hero.ID == in.Patient })
			if index < 0 {
				return world.TempleReceipt{}, temple.ErrTreatment
			}
			hero, cost, err := temple.Treat(admit.visitor.Heroes[index], admit.rites, in.Service)
			if err != nil {
				return world.TempleReceipt{}, err
			}
			if admit.visitor.Purse < cost {
				return world.TempleReceipt{}, errTemplePrice
			}
			admit.visitor.Heroes[index], admit.visitor.Purse = hero, admit.visitor.Purse-cost
			admit.visitor, err = founder.Save(ctx, tx, founderRuler(scope), admit.visitor)
			if err != nil {
				return world.TempleReceipt{}, err
			}
			return world.TempleReceipt{CommandID: in.CommandID, Cost: cost, View: admit.view()}, nil
		})
}
