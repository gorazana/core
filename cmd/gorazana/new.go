package main

import (
	"fmt"
	"runtime/debug"
	"strings"

	"github.com/gorazana/core/internal/appinit"
)

const newUsage = "gorazana new <dir> [--core <checkout>] [--skip-frontend]"

func parseNew(args []string) (appinit.Options, error) {
	var o appinit.Options
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--skip-frontend":
			o.SkipFrontend = true
		case arg == "--core" || strings.HasPrefix(arg, "--core="):
			_, core, assigned := strings.Cut(arg, "=")
			if !assigned && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				core = args[i]
			}
			if strings.TrimSpace(core) == "" {
				return o, fmt.Errorf("--core needs a checkout directory")
			}
			o.Core = core
		case strings.HasPrefix(arg, "-"):
			return o, fmt.Errorf("unknown option %q; usage: %s", arg, newUsage)
		default:
			if o.Dir != "" || strings.TrimSpace(arg) == "" {
				return o, fmt.Errorf("usage: %s", newUsage)
			}
			o.Dir = arg
		}
	}
	if o.Dir == "" {
		return o, fmt.Errorf("usage: %s", newUsage)
	}
	return o, nil
}

// A development build can report a local +dirty version that no Go proxy
// can provide. Only pass a published build identity to the installer.
func buildVersion(info *debug.BuildInfo) string {
	if info == nil || info.Main.Path != "github.com/gorazana/core" || info.Main.Version == "(devel)" || strings.HasSuffix(info.Main.Version, "+dirty") {
		return ""
	}
	return info.Main.Version
}

func newApp(args []string) error {
	o, err := parseNew(args)
	if err != nil {
		return err
	}
	info, _ := debug.ReadBuildInfo()
	o.Version = buildVersion(info)
	if err = appinit.Create(o); err != nil {
		return err
	}
	fmt.Printf("Application ready in %s.\nTo serve it:\n  cd '%s'\n", o.Dir, strings.ReplaceAll(o.Dir, "'", "'\\''"))
	if o.SkipFrontend {
		fmt.Println("  npm ci && npm run types && npm run glyphs && npm run build")
	}
	fmt.Println("  go run .")
	return nil
}
