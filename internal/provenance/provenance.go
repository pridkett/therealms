// Package provenance reviews the declared sources of content pack entries.
package provenance

import (
	"fmt"
	"strings"
)

const Format = "realms.pack-provenance.v1"

// Manifest lists the entries proposed for a particular pack release.
type Manifest struct {
	Format    string  `json:"format"`
	Namespace string  `json:"namespace"`
	Version   string  `json:"version"`
	Entries   []Entry `json:"entries"`
}

type Entry struct {
	ID          string  `json:"id"`
	Kind        string  `json:"kind"`
	Provenance  *Source `json:"provenance,omitempty"`
	Replacement string  `json:"replacement,omitempty"`
}

type Source struct {
	Basis        string `json:"basis"`
	Origin       string `json:"origin"`
	Edition      string `json:"edition"`
	Reference    string `json:"reference"`
	Attribution  string `json:"attribution"`
	PermittedUse string `json:"permitted_use"`
	License      string `json:"license,omitempty"`
	Changes      string `json:"changes,omitempty"`
}

type Disposition string

const (
	Original   Disposition = "original"
	Attributed Disposition = "attributed"
	Missing    Disposition = "missing"
	Replaced   Disposition = "replaced"
)

type Finding struct {
	Entry
	Disposition Disposition `json:"disposition"`
	Problems    []string    `json:"problems,omitempty"`
}

type Report struct {
	Namespace    string    `json:"namespace"`
	Version      string    `json:"version"`
	ReleaseReady bool      `json:"release_ready"`
	Entries      []Finding `json:"entries"`
}

// Review checks the recorded provenance, leaving license interpretation and
// verification of the declared sources to the publisher.
func Review(manifest Manifest) (Report, error) {
	if manifest.Format != Format {
		return Report{}, fmt.Errorf("unsupported provenance format %q", manifest.Format)
	}
	if blank(manifest.Namespace) || blank(manifest.Version) || len(manifest.Entries) == 0 {
		return Report{}, fmt.Errorf("provenance manifest needs a namespace, version and entries")
	}

	findings := make([]Finding, 0, len(manifest.Entries))
	byID := make(map[string]int, len(manifest.Entries))
	for i, entry := range manifest.Entries {
		if blank(entry.ID) || blank(entry.Kind) {
			return Report{}, fmt.Errorf("entry %d needs an ID and kind", i+1)
		}
		if _, exists := byID[entry.ID]; exists {
			return Report{}, fmt.Errorf("duplicate entry ID %q", entry.ID)
		}
		byID[entry.ID] = i
		disposition, problems := reviewSource(entry.Provenance)
		findings = append(findings, Finding{Entry: entry, Disposition: disposition, Problems: problems})
	}

	ready := true
	for i := range findings {
		finding := &findings[i]
		if finding.Replacement != "" {
			reviewReplacement(finding, findings, byID)
		}
		ready = ready && finding.Disposition != Missing
	}

	return Report{Namespace: manifest.Namespace, Version: manifest.Version, ReleaseReady: ready, Entries: findings}, nil
}

func reviewReplacement(finding *Finding, findings []Finding, byID map[string]int) {
	i, exists := byID[finding.Replacement]
	if exists {
		target := findings[i]
		if target.Kind == finding.Kind && target.Replacement == "" && target.Disposition != Missing {
			finding.Disposition = Replaced
			finding.Problems = nil
			return
		}
	}
	finding.Disposition = Missing
	finding.Problems = append(finding.Problems, "replacement must name an original or attributed entry of the same kind")
}

func reviewSource(source *Source) (Disposition, []string) {
	if source == nil {
		return Missing, []string{"provenance is required"}
	}

	type field struct{ name, value string }
	fields := []field{
		{"origin", source.Origin},
		{"edition", source.Edition},
		{"reference", source.Reference},
		{"attribution", source.Attribution},
		{"permitted_use", source.PermittedUse},
	}
	if source.Basis == string(Attributed) {
		fields = append(fields, field{"license", source.License}, field{"changes", source.Changes})
	}

	var problems []string
	disposition := Disposition(source.Basis)
	if disposition != Original && disposition != Attributed {
		problems = append(problems, "basis must be original or attributed")
	}
	for _, field := range fields {
		if blank(field.value) {
			problems = append(problems, field.name+" is required")
		}
	}
	if len(problems) > 0 {
		return Missing, problems
	}
	return disposition, nil
}

func blank(value string) bool {
	return strings.TrimSpace(value) == ""
}
