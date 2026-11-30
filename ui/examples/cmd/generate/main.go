package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gorazana/core/ui/codegen"
	"github.com/gorazana/core/ui/examples"
)

func main() {
	directory := flag.String("out", "ui/examples", "example directory")
	check := flag.Bool("check", false, "report drift without changing generated files")
	flag.Parse()
	registry, err := examples.Candidate()
	if err != nil {
		fail(err)
	}
	output, err := codegen.Generate(codegen.Spec{Package: "generated", RuntimeImport: "../../../resources/js/lib/ui/contract", Registry: registry})
	if err != nil {
		fail(err)
	}
	files := []struct {
		name string
		data []byte
	}{{"wire_gen.go", output.Go}, {"wire.ts", output.TypeScript}, {"client-manifest.json", output.Manifest}}
	fixtures, err := examples.Fixtures(registry)
	if err != nil {
		fail(err)
	}
	fixtureBytes, err := json.MarshalIndent(fixtures, "", "  ")
	if err != nil {
		fail(err)
	}
	files = append(files, struct {
		name string
		data []byte
	}{"fixtures.json", append(fixtureBytes, '\n')})
	for _, file := range files {
		path := filepath.Join(*directory, "generated", file.name)
		if *check {
			existing, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(existing, file.data) {
				fail(fmt.Errorf("generated contract drift: %s", path))
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			fail(err)
		}
		if err := os.WriteFile(path, file.data, 0644); err != nil {
			fail(err)
		}
	}
	fmt.Printf("UI contract generation verified: %d pages, %d selected types\n", len(registry.Pages()), len(registry.Types()))
}
func fail(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
