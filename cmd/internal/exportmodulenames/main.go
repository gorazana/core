// Command exportmodulenames writes the portable module naming rules for Node tooling.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/gorazana/core/internal/modulelayout"
)

func main() {
	out := flag.String("out", "", "destination for module naming rules")
	flag.Parse()
	data, err := json.MarshalIndent(modulelayout.NameRules(), "", "  ")
	if err == nil {
		err = os.WriteFile(*out, append(data, '\n'), 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
