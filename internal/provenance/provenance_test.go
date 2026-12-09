package provenance

import (
	"slices"
	"strings"
	"testing"
)

func TestReviewRejectsInvalidReplacement(t *testing.T) {
	original := &Source{
		Basis:        "original",
		Origin:       "The Realms test pack",
		Edition:      "1",
		Reference:    "test pack",
		Attribution:  "The Realms",
		PermittedUse: "Include in test pack",
	}
	tests := []struct {
		name        string
		replacement string
	}{
		{"unknown", "absent"},
		{"self", "candidate"},
		{"wrong kind", "art"},
		{"missing provenance", "unverified"},
		{"replacement chain", "draft"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report, err := Review(Manifest{
				Format: Format, Namespace: "test", Version: "0.1.0",
				Entries: []Entry{
					{ID: "candidate", Kind: "creature", Replacement: tt.replacement},
					{ID: "art", Kind: "artwork", Provenance: original},
					{ID: "unverified", Kind: "creature"},
					{ID: "draft", Kind: "creature", Replacement: "original"},
					{ID: "original", Kind: "creature", Provenance: original},
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			finding := report.Entries[0]
			if report.ReleaseReady || finding.Disposition != Missing || len(finding.Problems) == 0 {
				t.Fatalf("invalid replacement passed review: %+v", finding)
			}
		})
	}
}

func TestReviewReportsIncompleteAttribution(t *testing.T) {
	manifest := Manifest{
		Format: Format, Namespace: "test", Version: "0.1.0",
		Entries: []Entry{{ID: "art", Kind: "artwork", Provenance: &Source{
			Basis:        "attributed",
			Origin:       "Example archive",
			Edition:      "1",
			Reference:    "example.png",
			PermittedUse: "Redistribute",
		}}},
	}
	report, err := Review(manifest)
	if err != nil {
		t.Fatal(err)
	}
	finding := report.Entries[0]
	want := []string{"attribution is required", "license is required", "changes is required"}
	if report.ReleaseReady || finding.Disposition != Missing || !slices.Equal(finding.Problems, want) {
		t.Fatalf("incomplete artwork provenance: %+v", finding)
	}
}

func TestReviewRejectsDuplicateIDs(t *testing.T) {
	manifest := Manifest{
		Format: Format, Namespace: "test", Version: "0.1.0",
		Entries: []Entry{{ID: "asset", Kind: "artwork"}, {ID: "asset", Kind: "creature"}},
	}
	_, err := Review(manifest)
	if err == nil || !strings.Contains(err.Error(), `duplicate entry ID "asset"`) {
		t.Fatalf("Review error = %v, want duplicate entry ID", err)
	}
}
