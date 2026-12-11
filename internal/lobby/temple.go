package lobby

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/internal/temple"
	"github.com/pridkett/therealms/world"
)

func visitTemple(ctx context.Context, terminal *door.Session, client *world.Client, scope world.Scope, host string) error {
	doorsound.Scene("temple")
	var notice string
	for {
		view, err := client.Temple(ctx, world.RulerQueryScope{Scope: scope, Target: host})
		if err != nil {
			var refusal *world.RemoteError
			if !errors.As(err, &refusal) {
				return err
			}
			_, err = chooseAdventure(terminal, terminal.GetKey, screen.Menu{
				Title: "Temple", Info: []string{refusal.Message}, Theme: screen.Amber,
				Items: []screen.Item{{Key: 'B', Label: "Back"}},
			})
			return err
		}
		items := make([]screen.Item, 0, len(view.Patients)+1)
		for i, patient := range view.Patients {
			detail := fmt.Sprintf("%s, %d/%d HP", patient.Status, patient.HP, patient.MaxHP)
			switch patient.Service {
			case temple.HealOrdinary:
				detail += fmt.Sprintf(". Restore to %d HP for %d gold.", patient.ResultHP, patient.Cost)
			case temple.RaiseDead:
				detail += fmt.Sprintf(". Raise to %d HP for %d gold.", patient.ResultHP, patient.Cost)
			}
			items = append(items, screen.Item{Key: byte('1' + i), Label: patient.Name, Detail: detail,
				Disabled: patient.Service == "" || patient.Cost > view.Purse})
		}
		items = append(items, screen.Item{Key: 'B', Label: "Back"})
		info := []string{fmt.Sprintf("Company purse %d gold.", view.Purse)}
		if notice != "" {
			info = append(info, notice)
		}
		selected, err := chooseAdventure(terminal, terminal.GetKey, screen.Menu{
			Title: view.Town + " temple", Info: info, Theme: screen.Amber, Items: items,
		})
		if err != nil || selected < 0 || selected >= len(view.Patients) {
			return err
		}
		patient := view.Patients[selected]
		reply, err := client.OrderTemple(ctx, world.TempleOrder{
			Scope: scope, Target: host, CommandID: rand.Text(), Revision: view.Revision, Patient: patient.Patient, Service: patient.Service,
		})
		doorsound.Result(err, "temple-heal")
		if err != nil {
			var refusal *world.RemoteError
			if !errors.As(err, &refusal) {
				return err
			}
			notice = refusal.Message
			continue
		}
		notice = fmt.Sprintf("%s received treatment for %d gold.", patient.Name, reply.Cost)
	}
}
