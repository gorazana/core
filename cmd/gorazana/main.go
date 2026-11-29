// Command gorazana installs the Gorazana core into a Goravel application.
//
//	go run github.com/gorazana/core/cmd/gorazana@latest install [--dry-run] [--version vX] [--replace ../core]
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/gorazana/core/installer"
	"github.com/gorazana/core/testbench"
)

func main() {
	if len(os.Args) >= 2 && (os.Args[1] == "add" || os.Args[1] == "remove") {
		if err := packageCommand(os.Args[1], os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "gorazana "+os.Args[1]+":", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "new" {
		if err := newApp(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "gorazana new:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "testbench" {
		if err := testbench.Run(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "gorazana testbench:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "new-package" {
		if err := newPackage(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "gorazana new-package:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) < 2 || os.Args[1] != "install" {
		fmt.Fprintln(os.Stderr, "usage:\n  "+newUsage+"\n  "+packageUsage+"\n  gorazana install [--dir .] [--dry-run] [--version latest] [--replace <core checkout>]\n  gorazana new-package <key> --group <group> [--org gorazana]\n  gorazana testbench <init|add|test|serve|reset> [--dir <app>]")
		os.Exit(2)
	}
	fs := flag.NewFlagSet("install", flag.ExitOnError)
	opts := installer.Options{}
	fs.StringVar(&opts.Dir, "dir", ".", "Goravel application root")
	fs.StringVar(&opts.Version, "version", "latest", "core version to require")
	fs.StringVar(&opts.Replace, "replace", "", "local core checkout (development)")
	fs.BoolVar(&opts.DryRun, "dry-run", false, "print the plan only")
	_ = fs.Parse(os.Args[2:])
	if err := installer.Install(opts); err != nil {
		fmt.Fprintln(os.Stderr, "gorazana install:", err)
		os.Exit(1)
	}
}
