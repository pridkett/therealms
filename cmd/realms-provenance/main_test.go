package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/pridkett/therealms/internal/provenance"
)

func TestRunReportsProvenanceDispositions(t *testing.T) {
	fixture := filepath.Join("..", "..", "examples", "provenance.json")
	var output, errors bytes.Buffer
	if status := run([]string{fixture}, &output, &errors); status != 1 || errors.Len() != 0 {
		t.Fatalf("fixture returned status %d and stderr %q", status, &errors)
	}
	var report provenance.Report
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	want := map[string]provenance.Disposition{
		"creature.mooring-drake":            provenance.Original,
		"rule.ability-check":                provenance.Attributed,
		"artwork.river-ward-pump-house":     provenance.Original,
		"creature.river-gate-foe-candidate": provenance.Replaced,
		"creature.unverified-cavern-foe":    provenance.Missing,
	}
	if report.ReleaseReady || len(report.Entries) != len(want) {
		t.Fatalf("unexpected fixture report: %+v", report)
	}
	for _, finding := range report.Entries {
		if finding.Disposition != want[finding.ID] {
			t.Fatalf("%s disposition = %s, want %s", finding.ID, finding.Disposition, want[finding.ID])
		}
	}

	// Omit the unresolved candidate from the proposed release and retry.
	manifest := provenance.Manifest{Format: provenance.Format, Namespace: report.Namespace, Version: report.Version}
	for _, finding := range report.Entries {
		if finding.Disposition != provenance.Missing {
			manifest.Entries = append(manifest.Entries, finding.Entry)
		}
	}
	content, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	output.Reset()
	if status := run([]string{path}, &output, &errors); status != 0 || errors.Len() != 0 {
		t.Fatalf("reviewed manifest returned status %d and stderr %q", status, &errors)
	}
	report = provenance.Report{}
	if err := json.Unmarshal(output.Bytes(), &report); err != nil || !report.ReleaseReady {
		t.Fatalf("reviewed manifest must be release-ready, report %+v, error %v", report, err)
	}
}
