package main

import (
	"strings"
	"testing"

	"github.com/pridkett/therealms/internal/lobby"
)

func TestDoorRejectsMalformedHostRealmListBeforeLegacyLaunch(t *testing.T) {
	t.Setenv(lobby.RealmListEnvironment, `{"unexpected":true}`)
	err := run(t.Context(), []string{"door", "--world-id", "legacy", "--socket", "/run/legacy.sock"})
	if err == nil || !strings.Contains(err.Error(), "realm list must be a JSON array") {
		t.Fatalf("door with malformed host list and legacy flags: %v", err)
	}
}
