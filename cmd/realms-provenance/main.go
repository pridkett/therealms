// realms-provenance reports the declared provenance of a content pack release.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/pridkett/therealms/internal/provenance"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "Usage: realms-provenance <manifest.json>")
		return 2
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	var manifest provenance.Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	report, err := provenance.Review(manifest)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if !report.ReleaseReady {
		return 1
	}
	return 0
}
