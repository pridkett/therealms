package lobby

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/pridkett/doorgames-common/door"
	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/internal/doorsound"
	"github.com/pridkett/therealms/world"
)

// RealmListEnvironment contains the connected realms an authenticated caller can
// access. The BBS launcher supplies the list and the private worker sockets.
const RealmListEnvironment = "RENEGADE_REALMS_JSON"

// Realm identifies an eligible worker and its public name. The private socket
// is used only to connect to that worker.
type Realm struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Socket string `json:"socket"`
}

var realmIDPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

// DecodeRealms validates the trusted launcher envelope. An empty array means
// the caller has no eligible realms. The caller handles absent configuration.
func DecodeRealms(raw string) ([]Realm, error) {
	var realms []Realm
	if err := json.Unmarshal([]byte(raw), &realms); err != nil || realms == nil {
		return nil, errors.New("realm list must be a JSON array")
	}
	ids := make(map[string]bool, len(realms))
	sockets := make(map[string]bool, len(realms))
	names := make(map[string]int, len(realms))
	for i := range realms {
		realm := &realms[i]
		if !realmIDPattern.MatchString(realm.ID) || ids[realm.ID] {
			return nil, fmt.Errorf("realm %d has an invalid or repeated ID", i+1)
		}
		if !filepath.IsAbs(realm.Socket) || strings.ContainsFunc(realm.Socket, unicode.IsControl) {
			return nil, fmt.Errorf("realm %d has an invalid worker socket", i+1)
		}
		realm.Socket = filepath.Clean(realm.Socket)
		if sockets[realm.Socket] {
			return nil, fmt.Errorf("realm %d has a repeated worker socket", i+1)
		}
		if strings.ContainsFunc(realm.Name, unicode.IsControl) {
			return nil, fmt.Errorf("realm %d has an invalid name", i+1)
		}
		realm.Name = strings.TrimSpace(realm.Name)
		if realm.Name == "" {
			realm.Name = realm.ID
		}
		ids[realm.ID] = true
		sockets[realm.Socket] = true
		names[strings.ToLower(realm.Name)]++
	}
	for i := range realms {
		realm := &realms[i]
		if names[strings.ToLower(realm.Name)] > 1 {
			realm.Name += " (" + realm.ID + ")"
		}
	}
	return realms, nil
}

func browseRealms(ctx context.Context, session *door.Session, realms []Realm, action door.Key, sound *doorsound.Player) error {
	operator := operatorAllowed(session.Ctx)
	selected := 0
	var notice string
	for ctx.Err() == nil {
		menu := realmMenu(realms, operator, action)
		menu.Default, menu.Subtitle = selected, notice
		if action != 'A' {
			decorateRealmMenu(ctx, session, realms, &menu)
		}
		i, err := chooseAdventure(session, session.GetKey, menu)
		if err != nil {
			return err
		}
		switch {
		case operator && (i < 0 || menu.Items[i].Key == 'B'):
			return nil
		case i < 0 || i >= len(realms):
			return errReturnToBBS
		}

		realm := realms[i]
		selected = i
		client := world.NewClient(realm.Socket)
		if !realmReady(ctx, client, realm.ID) {
			client.Close()
			notice = realm.Name + " is currently unavailable."
			continue
		}
		err = enterRealm(ctx, session, client, realm.ID, realm.Name, action, true, sound)
		client.Close()
		if err != nil {
			return err
		}
		notice = ""
	}
	return nil
}

func realmMenu(realms []Realm, operator bool, action door.Key) screen.Menu {
	title := "Choose a realm"
	detail := "Rulers and campaign progress are saved separately in each realm."
	if action == 'A' {
		title = "Choose a realm to administer"
		detail = "Changes apply to the selected realm. The Renegade door catalog defines which realms are available."
	}
	items := make([]screen.Item, 0, len(realms)+2)
	for i, realm := range realms {
		var key byte
		if i < 9 {
			key = byte('1' + i)
		}
		items = append(items, screen.Item{Key: key, Label: realm.Name})
	}
	if operator {
		items = append(items, screen.Item{Key: 'B', Label: "Back to title"})
	}
	items = append(items, screen.Item{Key: 'Q', Label: "Return to BBS"})
	return screen.Menu{
		Title: title,
		Items: items,
		Info:  []string{detail},
		Theme: screen.Amber,
	}
}

func decorateRealmMenu(ctx context.Context, terminal *door.Session, realms []Realm, menu *screen.Menu) {
	if terminal.Ctx.BoardID == "" || terminal.Ctx.PlayerID < 1 {
		return
	}
	ownerID := world.BBSOwnerID(terminal.Ctx.BoardID, terminal.Ctx.PlayerID)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var group sync.WaitGroup
	for i, realm := range realms {
		group.Go(func() {
			client := world.NewClient(realm.Socket)
			defer client.Close()
			page, err := client.ListRulers(ctx, world.RulerQuery{
				OwnerRef: world.OwnerRef{WorldID: realm.ID, OwnerID: ownerID}, Limit: 1,
			})
			if err != nil {
				menu.Items[i].Detail = "Status unavailable"
				return
			}
			if page.Activity != nil {
				label, detail := realmActivity(*page.Activity)
				if label != "" {
					menu.Items[i].Label += " · " + label
				}
				menu.Items[i].Detail = detail
			}
		})
	}
	group.Wait()
}

func controllerNotice(controller string) string {
	switch controller {
	case world.TerminalController:
		return "Your terminal session is active in this realm."
	case world.MCPController:
		return "Your MCP agent is active in this realm."
	default:
		return ""
	}
}

func realmActivity(activity world.RealmActivity) (label, detail string) {
	switch {
	case activity.Controller == world.TerminalController:
		label, detail = "Terminal active", controllerNotice(activity.Controller)
	case activity.Controller == world.MCPController:
		label, detail = "MCP agent active", controllerNotice(activity.Controller)
	case activity.Interior != "":
		label, detail = "Encounter saved", "Continue your saved encounter."
	case activity.Overland:
		label, detail = "Overland saved", "Continue on the overland map."
	case activity.Interrupted && activity.PlayedToday:
		label, detail = "Disconnected", "Your progress for this day is saved."
	case activity.PlayedToday:
		label, detail = "Played today", "Your progress for this day is saved."
	}
	if !activity.LastConnected.IsZero() {
		if detail != "" {
			detail += " "
		}
		detail += "Last connected " + activity.LastConnected.UTC().Format("Jan 2, 2006 at 15:04 UTC") + "."
	}
	return label, detail
}
