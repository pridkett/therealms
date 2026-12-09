package worker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pridkett/therealms/world"
)

func TestRestartAfterLostReply(t *testing.T) {
	config := testConfig(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	process := startProcess(t, config)
	client := world.NewClient(config.Socket)
	defer client.Close()
	waitForStatus(t, ctx, client, config.WorldID)

	command := world.SpendMovement{
		Scope: testSession(t, ctx, client, config.WorldID), CommandID: "lost-receipt",
		Amount: 12,
	}
	// Send the command without reading its reply. A separate connection
	// observes the committed debit before the supervisor kills the worker.
	conn, err := net.Dial("unix", config.Socket)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(command)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"http://world/v1/commands/spend-movement", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	if err := req.Write(conn); err != nil {
		t.Fatal(err)
	}
	waitForSnapshot(t, ctx, client, command.Scope, 1)

	if err := process.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = process.Wait()
	client.Close()
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	// The stale socket and writer lock file remain after SIGKILL.
	startProcess(t, config)
	waitForStatus(t, ctx, client, config.WorldID)

	next := world.SpendMovement{
		Scope: command.Scope, CommandID: "next-move",
		ExpectedRevision: 1, Amount: 1,
	}
	if receipt, err := client.SpendMovement(ctx, next); err != nil || receipt.Outcome != world.Spent || receipt.EventCursor != 2 {
		t.Fatalf("next command = %+v, %v", receipt, err)
	}
	assigned := command.Scope
	assigned.SessionID = ""
	want := world.Receipt{
		CommandID: command.CommandID, Outcome: world.Spent, EventCursor: 1,
		Snapshot: world.Snapshot{Scope: assigned, Revision: 1, RemainingMovement: 84},
	}
	if receipt, err := client.SpendMovement(ctx, command); err != nil || receipt != want {
		t.Fatalf("replayed command = %+v, %v; want %+v", receipt, err, want)
	}
	snapshot, err := client.Snapshot(ctx, command.Scope)
	if err != nil || snapshot.Revision != 2 || snapshot.RemainingMovement != 83 {
		t.Fatalf("current snapshot = %+v, %v", snapshot, err)
	}
}

func TestWorkerProcess(t *testing.T) {
	socket := os.Getenv("REALMS_TEST_WORKER_SOCKET")
	if socket == "" {
		return
	}
	if err := Run(t.Context(), Config{
		Socket: socket, Database: os.Getenv("REALMS_TEST_WORKER_DATABASE"),
		WorldID: os.Getenv("REALMS_TEST_WORKER_ID"),
	}); err != nil {
		t.Fatal(err)
	}
}

func startProcess(t *testing.T, config Config) *exec.Cmd {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable, "-test.run=^TestWorkerProcess$")
	cmd.Env = append(os.Environ(),
		"REALMS_TEST_WORKER_SOCKET="+config.Socket,
		"REALMS_TEST_WORKER_DATABASE="+config.Database,
		"REALMS_TEST_WORKER_ID="+config.WorldID,
	)
	cmd.Stdout, cmd.Stderr = io.Discard, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	return cmd
}

func TestSpendsAndReceiptsAcrossCallers(t *testing.T) {
	config := testConfig(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- Run(ctx, config) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	client := world.NewClient(config.Socket)
	defer client.Close()
	requestCtx, stop := context.WithTimeout(ctx, 10*time.Second)
	defer stop()
	waitForStatus(t, requestCtx, client, config.WorldID)

	command := world.SpendMovement{
		Scope: testSession(t, requestCtx, client, config.WorldID), CommandID: "concurrent", Amount: 12,
	}
	assigned := command.Scope
	assigned.SessionID = ""
	want := world.Receipt{
		CommandID: command.CommandID, Outcome: world.Spent, EventCursor: 1,
		Snapshot: world.Snapshot{Scope: assigned, Revision: 1, RemainingMovement: 84},
	}
	var callers sync.WaitGroup
	for range 16 {
		callers.Go(func() {
			if receipt, err := client.SpendMovement(requestCtx, command); err != nil || receipt != want {
				t.Errorf("concurrent command = %+v, %v; want %+v", receipt, err, want)
			}
		})
	}
	callers.Wait()

	changed := command
	changed.Amount = 1
	_, err := client.SpendMovement(requestCtx, changed)
	checkRemoteError(t, err, "command_id_conflict")
	changed = command
	changed.OwnerID = "another-account"
	_, err = client.SpendMovement(requestCtx, changed)
	checkRemoteError(t, err, "wrong_owner")

	stale := command
	stale.CommandID = "stale"
	if receipt, err := client.SpendMovement(requestCtx, stale); err != nil || receipt.Outcome != world.RevisionConflict {
		t.Fatalf("stale command = %+v, %v", receipt, err)
	}
	short := command
	short.CommandID = "short"
	short.ExpectedRevision = 1
	short.Amount = 85
	if receipt, err := client.SpendMovement(requestCtx, short); err != nil || receipt.Outcome != world.InsufficientMovement {
		t.Fatalf("over-budget command = %+v, %v", receipt, err)
	}

	claimed := config
	claimed.Socket = filepath.Join(filepath.Dir(config.Socket), "other.sock")
	if err := Run(requestCtx, claimed); err == nil || !strings.Contains(err.Error(), "another worker holds") {
		t.Fatalf("second worker = %v", err)
	}

	_, err = client.Status(requestCtx, "another-world")
	checkRemoteError(t, err, "wrong_world")
}

func TestDatabaseKeepsInstallationIdentity(t *testing.T) {
	config := testConfig(t)
	db, err := openStore(t.Context(), config.Database, config.WorldID)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := openStore(t.Context(), config.Database, "different-world"); !errors.Is(err, errWorld) {
		t.Fatalf("open wrong world = %v", err)
	}
}

func testConfig(t *testing.T) Config {
	t.Helper()
	// Darwin limits Unix socket paths to 104 bytes.
	root, err := os.MkdirTemp("/tmp", "rlm-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(root); err != nil {
			t.Error(err)
		}
	})
	return Config{Socket: filepath.Join(root, "w.sock"), Database: filepath.Join(root, "world.db"), WorldID: "westgate"}
}

func testSession(t *testing.T, ctx context.Context, client *world.Client, worldID string) world.Scope {
	t.Helper()
	owner := world.OwnerRef{WorldID: worldID, OwnerID: "42"}
	page, err := client.ListRulers(ctx, world.RulerQuery{OwnerRef: owner})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Rulers) == 0 {
		if _, err := client.CreateRuler(ctx, world.CreateRuler{OwnerRef: owner, RequestID: "test-founder", Name: "Test ruler"}); err != nil {
			t.Fatal(err)
		}
	}
	scope, err := client.StartSession(ctx, world.RulerRef{WorldID: worldID, OwnerID: owner.OwnerID})
	if err != nil {
		t.Fatal(err)
	}
	return scope
}

func waitForStatus(t *testing.T, ctx context.Context, client *world.Client, worldID string) {
	t.Helper()
	for {
		status, err := client.Status(ctx, worldID)
		if status.WorldID == worldID && status.SchemaVersion == len(migrations) && err == nil {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("worker did not become ready: %+v, %v", status, err)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func waitForSnapshot(t *testing.T, ctx context.Context, client *world.Client, scope world.Scope, revision int64) {
	t.Helper()
	for {
		snapshot, err := client.Snapshot(ctx, scope)
		if snapshot.Revision == revision && err == nil {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("worker did not reach revision %d: %+v, %v", revision, snapshot, err)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func checkRemoteError(t *testing.T, err error, code string) {
	t.Helper()
	var remote *world.RemoteError
	if !errors.As(err, &remote) || remote.Code != code {
		t.Fatalf("remote error = %v; want %s", err, code)
	}
}
