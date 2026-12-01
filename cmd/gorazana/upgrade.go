package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/gorazana/core/internal/appupgrade"
	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/corecompat"
)

func upgradeApp(args []string) error {
	flags := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("dir", ".", "application directory")
	to := flags.String("to", "", "release version to upgrade to")
	dry := flags.Bool("dry-run", false, "preview without changing the app")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("usage: gorazana upgrade [--to vX.Y.Z] [--dry-run]")
	}
	return appupgrade.Run(clioutput.Context(), appupgrade.Options{Root: *dir, To: *to, DryRun: *dry, Out: clioutput.Stream(clioutput.Writer()), Check: corecompat.Check})
}
