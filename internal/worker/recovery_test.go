package worker

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/doorgames-common/doormail"
	"github.com/pridkett/therealms/internal/expedition"
	"github.com/pridkett/therealms/world"
)

func TestWorldRecoveryRehearsal(t *testing.T) {
	t.Setenv("RENEGADE_SERVICE_CONTEXT_JSON", `{"board_id":"board","installation_id":"westgate","service_identity_status":"disabled"}`)
	t.Setenv("RENEGADE_MAIL_SOCKET", "")
	t.Setenv("RENEGADE_MAIL_CREDENTIAL", "")
	now := instant("2026-12-10T06:59:55Z")
	config, clock := timedConfig(t, now)
	client, _, ctx := runTimedWorld(t, config)
	owner := world.OwnerRef{WorldID: config.WorldID, OwnerID: world.BBSOwnerID("board", 42)}
	limit := int64(1)
	if err := client.SetRulerLimit(ctx, world.RulerLimit{OwnerRef: world.OwnerRef{WorldID: config.WorldID}, Limit: &limit}); err != nil {
		t.Fatal(err)
	}
	if err := client.SetRulerLimit(ctx, world.RulerLimit{OwnerRef: owner}); err != nil {
		t.Fatal(err)
	}
	ruler, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: "first", Name: "Westgate keeper"})
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	scope, err := client.StartSession(ctx, world.RulerRef{
		WorldID: owner.WorldID, OwnerID: owner.OwnerID, RulerID: ruler.ID,
		MailEntry: &world.MailEntryOptions{BoardID: "board", PlayerID: 42, CopyToBBS: &yes},
	})
	if err != nil {
		t.Fatal(err)
	}
	start := world.WestgateStart{Scope: scope, CommandID: "enter-westgate", Approach: expedition.ApproachGallery, PartySize: 1}
	entrance, err := client.StartWestgate(ctx, start)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(entrance.Scene.Actions, func(command expedition.Command) bool {
		return command.Kind == expedition.WedgeChain
	})
	if index < 0 {
		t.Fatal("the real Westgate encounter had no chain action")
	}
	order := world.WestgateOrder{Scope: scope, CommandID: "wedge", Revision: entrance.Scene.Revision, Order: entrance.Scene.Actions[index]}
	wedged, err := client.OrderWestgate(ctx, order)
	if err != nil || wedged.Scene.Revision != 2 || wedged.Scene.Result != nil {
		t.Fatalf("live Westgate receipt = %+v, %v", wedged, err)
	}
	arrival := world.CampaignEffect{
		WorldID: config.WorldID, ID: "first-freight", Kind: "caravan_arrival", EffectiveAt: now.Add(10 * time.Second),
		Arrival: &world.CaravanArrival{SiteID: "westgate", RulerID: ruler.ID, DispatchedAt: now},
	}
	if err := client.ScheduleCampaignEffect(ctx, arrival); err != nil {
		t.Fatal(err)
	}
	mail, err := client.CheckMail(ctx, config.WorldID)
	if err != nil || mail.Pending != 1 || mail.Binding.State != doormail.Disabled || mail.OldestPending == nil {
		t.Fatalf("disabled board mail = %+v, %v", mail, err)
	}
	status, err := client.OperatorStatus(ctx, config.WorldID)
	if err != nil || status.Calendar.BoardZone != "America/New_York" || status.Calendar.BoardReset != "02:00" ||
		status.DefaultRulerLimit == nil || *status.DefaultRulerLimit != limit || status.RulerOverrides != 1 ||
		status.PendingCampaign != 1 || status.OverdueCampaign != 0 || status.NextCampaign == nil ||
		!status.NextCampaign.Equal(arrival.EffectiveAt) || len(status.Controllers) != 1 ||
		status.Controllers[0].RulerID != ruler.ID || status.Mail.Binding.State != doormail.Disabled || status.Mail.Pending != 1 {
		t.Fatalf("full operator status = %+v, %v", status, err)
	}
	if len(status.ContentPacks) != 1 || status.ContentPacks[0].Namespace != "westgate" ||
		status.ContentPacks[0].Version == "" || status.ContentPacks[0].Rules == "" || status.ContentPacks[0].Error != "" {
		t.Fatalf("worker did not identify its loaded encounter pack: %+v", status.ContentPacks)
	}
	data, err := json.Marshal(status)
	if err != nil || strings.Contains(string(data), scope.SessionID) || strings.Contains(string(data), "controller_grant") {
		t.Fatalf("operator status included a controller secret: %s, %v", data, err)
	}
	_, err = client.OperatorStatus(ctx, "another-world")
	checkRemoteError(t, err, "wrong_world")

	backup := filepath.Join(t.TempDir(), "backup ' % #.sqlite")
	if err := Backup(ctx, config.Database, backup, config.WorldID); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(backup)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("snapshot permissions = %v", info.Mode().Perm())
	}
	if _, err := client.SetMailCopies(ctx, scope, false); err != nil {
		t.Fatal(err)
	}
	if err := Backup(ctx, config.Database, backup, config.WorldID); err == nil || !strings.Contains(err.Error(), "destination already exists") {
		t.Fatalf("overwriting backup = %v", err)
	}

	restored := testConfig(t)
	restored.Now = config.Now
	if err := Restore(ctx, backup, restored.Database, "another-world"); !errors.Is(err, errWorld) {
		t.Fatalf("restore into wrong installation = %v", err)
	}
	if _, err := os.Stat(restored.Database); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("mismatched restore published a database: %v", err)
	}
	if err := Restore(ctx, backup, restored.Database, restored.WorldID); err != nil {
		t.Fatal(err)
	}
	clock.Store(now.Add(15 * time.Second).UnixNano())
	recovered, _, recoveredCtx := runTimedWorld(t, restored)
	recoveredStatus, err := recovered.OperatorStatus(recoveredCtx, restored.WorldID)
	if err != nil || recoveredStatus.Calendar.BoardDay != "2026-12-10" || recoveredStatus.Calendar.BoardReset != "02:00" ||
		recoveredStatus.Calendar.BoardZone != "America/New_York" || recoveredStatus.PendingCampaign != 0 ||
		recoveredStatus.DefaultRulerLimit == nil || *recoveredStatus.DefaultRulerLimit != limit || recoveredStatus.RulerOverrides != 1 {
		t.Fatalf("isolated recovered status = %+v, %v", recoveredStatus, err)
	}
	events, err := recovered.CampaignEvents(recoveredCtx, restored.WorldID, 0)
	if err != nil || len(events) != 2 || events[0].Kind != rolloverKind || events[1].ID != arrival.ID {
		t.Fatalf("recovered rollover and arrival = %+v, %v", events, err)
	}
	mail, err = recovered.CheckMail(recoveredCtx, restored.WorldID)
	if err != nil || mail.Pending != 1 || mail.Binding.State != doormail.Disabled {
		t.Fatalf("recovered queue = %+v, %v", mail, err)
	}
	mailbox, err := recovered.ListMail(recoveredCtx, scope, 0, 8)
	if err != nil || len(mailbox.Notices) != 1 || mailbox.Notices[0].CopyState != world.CopyPending {
		t.Fatalf("recovered private welcome = %+v, %v", mailbox, err)
	}
	if scene, err := recovered.Westgate(recoveredCtx, scope); err != nil || !reflect.DeepEqual(scene, wedged.Scene) {
		t.Fatalf("isolated encounter differs from committed scene: %v", err)
	}
	if replay, err := recovered.OrderWestgate(recoveredCtx, order); err != nil || !reflect.DeepEqual(replay, wedged) {
		t.Fatalf("isolated encounter did not recover its receipt: %v", err)
	}
	if err := Restore(ctx, backup, restored.Database, restored.WorldID); err == nil || !strings.Contains(err.Error(), "another worker holds") {
		t.Fatalf("overwriting live restore destination = %v", err)
	}
}

func TestBackupRejectsCorruptSourceAndStaleRestoreJournal(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	input := filepath.Join(root, "broken.sqlite")
	if err := os.WriteFile(input, []byte("not sqlite"), 0o600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "destination.sqlite")
	if err := Backup(ctx, input, output, "westgate"); err == nil {
		t.Fatal("backup published a corrupt database")
	}
	if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("corrupt snapshot appeared at its final location: %v", err)
	}
	if err := os.WriteFile(output+"-wal", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Restore(ctx, input, output, "westgate"); err == nil || !strings.Contains(err.Error(), "-wal") {
		t.Fatalf("restore with leftover WAL = %v", err)
	}
}
