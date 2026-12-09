package temple

import (
	"errors"
	"slices"

	"github.com/pridkett/therealms/internal/founder"
)

type Service string

const (
	HealOrdinary Service = "heal-ordinary"
	RaiseDead    Service = "raise-dead"
)

var ErrTreatment = errors.New("the temple cannot perform that treatment for this adventurer")

type Option struct {
	Patient  string            `json:"patient"`
	Name     string            `json:"name"`
	HP       int               `json:"hp"`
	MaxHP    int               `json:"max_hp"`
	Status   founder.Condition `json:"condition"`
	Service  Service           `json:"service,omitempty"`
	Cost     int               `json:"cost,omitempty"`
	ResultHP int               `json:"result_hp,omitempty"`
}

func Quote(hero founder.Hero, services []string) Option {
	option := Option{Patient: hero.ID, Name: hero.Name, HP: hero.HP, MaxHP: hero.MaxHP, Status: hero.Condition()}
	switch option.Status {
	case founder.Gone:
		return option
	case founder.Dead:
		if slices.Contains(services, string(RaiseDead)) {
			option.Service, option.Cost, option.ResultHP = RaiseDead, 100, 1
		}
	default:
		if hero.HP < hero.MaxHP && slices.Contains(services, "temple") {
			option.Service, option.Cost, option.ResultHP = HealOrdinary, 2, hero.MaxHP
		}
	}
	return option
}

func Treat(hero founder.Hero, services []string, service Service) (founder.Hero, int, error) {
	offer := Quote(hero, services)
	if offer.Service == "" || offer.Service != service {
		return hero, 0, ErrTreatment
	}
	hero.HP, hero.Stabilized = offer.ResultHP, false
	return hero, offer.Cost, nil
}
