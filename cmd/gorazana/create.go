package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/gorazana/core/internal/appinit"
	"github.com/gorazana/core/internal/apppackages"
	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/privateaccess"
	"github.com/gorazana/core/profiles"
	"github.com/spf13/cobra"
)

func (c *console) create(cmd *cobra.Command, args []string) error {
	f := cmd.Flags()
	profile, _ := f.GetString("profile")
	storage, _ := f.GetString("storage")
	frontend, _ := f.GetString("frontend")
	packages, _ := f.GetString("packages")
	pm, _ := f.GetString("pm")
	core, _ := f.GetString("core")
	skip, _ := f.GetBool("skip-frontend")
	if f.Changed("core") && (strings.TrimSpace(core) == "" || strings.HasPrefix(core, "-")) {
		return fmt.Errorf("--core needs a checkout directory")
	}
	var dir string
	if len(args) > 0 {
		dir = args[0]
	}
	if c.interactive && !c.noInteraction && !hasCommandFlags(cmd) && len(args) == 0 {
		reader := bufio.NewReader(c.in)
		for _, p := range []struct {
			label string
			value *string
		}{{"Application directory", &dir}, {"Package profile", &profile}, {"Database (sqlite/postgres)", &storage}, {"Frontend (build/skip)", &frontend}, {"Package manager (npm/pnpm)", &pm}, {"Additional packages (comma-separated)", &packages}} {
			fmt.Fprintf(c.out, "%s [%s]: ", p.label, *p.value)
			line, err := reader.ReadString('\n')
			if err != nil {
				return fmt.Errorf("read %s: %w", p.label, err)
			}
			if value := strings.TrimSpace(line); value != "" {
				*p.value = value
			}
		}
	}
	if strings.TrimSpace(dir) == "" {
		return fmt.Errorf("provide an application directory, for example: gorazana new store")
	}
	if storage != "sqlite" && storage != "postgres" {
		return fmt.Errorf("choose sqlite or postgres for --storage")
	}
	if storage == "postgres" {
		for _, key := range []string{"DB_HOST", "DB_DATABASE", "DB_USERNAME"} {
			if os.Getenv(key) == "" {
				return fmt.Errorf("PostgreSQL setup requires %s; configure DB_HOST, DB_DATABASE, DB_USERNAME and optional DB_PORT, DB_PASSWORD before creating the app", key)
			}
		}
	}
	if frontend != "build" && frontend != "skip" {
		return fmt.Errorf("choose build or skip for --frontend")
	}
	if skip && f.Changed("frontend") && frontend == "build" {
		return fmt.Errorf("--skip-frontend conflicts with --frontend build")
	}
	var extra []string
	if packages != "" {
		for _, p := range strings.Split(packages, ",") {
			p = strings.TrimSpace(p)
			if p == "" {
				return fmt.Errorf("--packages contains an empty package reference")
			}
			extra = append(extra, p)
		}
	}
	if pm != "npm" && pm != "pnpm" {
		return fmt.Errorf("choose npm or pnpm for --pm")
	}
	pmVersion, ok := systemProbe(cmd.Context())(pm, "--version")
	if !ok || strings.TrimSpace(pmVersion) == "" {
		return fmt.Errorf("install %s before creating the application", pm)
	}
	o := appinit.Options{PackageManager: pm + "@" + strings.TrimSpace(pmVersion), Dir: dir, Core: core, Storage: storage, SkipFrontend: skip || frontend == "skip"}
	o.Version = version()
	if _, err := os.Lstat(dir); err == nil {
		return fmt.Errorf("application directory %s already exists", dir)
	} else if !os.IsNotExist(err) {
		return err
	}
	remote, err := apppackages.PrivateDownloads("", extra)
	if err != nil {
		return err
	}
	if profile != "bare" {
		selected, err := profiles.Load(profile)
		if err != nil {
			return err
		}
		o.Version = selected.Core
		remote = append(remote, selected.Packages...)
	}
	if core == "" {
		remote = append([]string{privateaccess.Org + "core@" + o.Version}, remote...)
	}
	if err := privateaccess.Check(cmd.Context(), remote); err != nil {
		return err
	}
	if err := c.step("Creating application", func() error {
		if profile == "bare" {
			return appinit.Create(o)
		}
		return createProfileApp(o, profile)
	}); err != nil {
		return err
	}
	if len(extra) > 0 {
		if err := c.step("Installing additional packages", func() error { return apppackages.Add(apppackages.Options{Dir: dir, Output: clioutput.Writer()}, extra) }); err != nil {
			return err
		}
	}
	fmt.Fprintf(c.out, "Application ready in %s.\n", dir)
	if o.SkipFrontend {
		fmt.Fprintln(c.out, "Run gorazana build in the application directory to install dependencies and build the frontend.")
	}
	fmt.Fprintln(c.out, "Start the application with gorazana serve from its directory.")
	return nil
}
