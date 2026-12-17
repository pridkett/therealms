package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pridkett/therealms/world"
)

func TestServeSeedsBoardZoneFromAfterbaud(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "rlm-zone-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	socket := filepath.Join(root, "run", "worker.sock")
	args := []string{"serve", "--db", filepath.Join(root, "world.db"), "--socket", socket, "--world-id", "westgate"}

	t.Setenv("RENEGADE_BOARD_ZONE", "America/New_York")
	assertWorkerZone(t, socket, args, "America/New_York")

	t.Setenv("RENEGADE_BOARD_ZONE", "invalid-host-zone")
	assertWorkerZone(t, socket, args, "America/New_York")
	if err := run(t.Context(), append(slices.Clone(args), "--board-zone", "UTC")); err == nil ||
		!strings.Contains(err.Error(), "calendar settings differ") {
		t.Fatalf("explicit timezone mismatch = %v", err)
	}

	standalone := []string{"serve", "--db", filepath.Join(root, "override.db"), "--socket", socket,
		"--world-id", "westgate", "--board-zone", "UTC"}
	assertWorkerZone(t, socket, standalone, "UTC")
}

func assertWorkerZone(t *testing.T, socket string, args []string, zone string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	client := world.NewClient(socket)
	done := make(chan struct{})
	var serverErr error
	go func() {
		serverErr = run(ctx, args)
		close(done)
	}()
	defer func() {
		client.Close()
		cancel()
		<-done
		if serverErr != nil {
			t.Error(serverErr)
		}
	}()
	retry := time.NewTicker(10 * time.Millisecond)
	defer retry.Stop()
	for {
		calendar, err := client.Calendar(ctx, "westgate")
		if err == nil {
			if calendar.BoardZone != zone {
				t.Fatalf("worker timezone = %s; want %s", calendar.BoardZone, zone)
			}
			return
		}
		select {
		case <-done:
			t.Fatalf("worker exited before serving the calendar: %v", serverErr)
		case <-ctx.Done():
			t.Fatalf("worker calendar unavailable: %v", err)
		case <-retry.C:
		}
	}
}
