package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/gorazana/core/installer"
	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/testbench"
	"github.com/spf13/cobra"
)

func command(parent *cobra.Command, group, use, short, arguments string, examples []string, args cobra.PositionalArgs, run func(*cobra.Command, []string) error) *cobra.Command {
	cmd := &cobra.Command{Use: use, Short: short, GroupID: group, Args: args, Annotations: map[string]string{"arguments": arguments}, Example: "  gorazana " + strings.Join(examples, "\n  gorazana "), RunE: run}
	parent.AddCommand(cmd)
	return cmd
}
func (c *console) operations(root *cobra.Command) {
	step := func(label string, fn func([]string) error) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			return c.step(label, func() error { return fn(forward(cmd, args)) })
		}
	}
	newCmd := command(root, "app", "new [directory]", "Create a Gorazana application", "directory   New application directory", []string{"new store", "new store --skip-frontend"}, cobra.MaximumNArgs(1), c.create)
	newCmd.Flags().String("core", "", "Use a local core checkout")
	newCmd.Flags().String("profile", "bare", "Package profile (bare or education)")
	newCmd.Flags().String("storage", "sqlite", "Application database (sqlite or postgres)")
	newCmd.Flags().String("frontend", "build", "Build frontend assets now or defer (build or skip)")
	newCmd.Flags().String("packages", "", "Additional comma-separated package references")
	newCmd.Flags().String("pm", "npm", "Frontend package manager (npm or pnpm)")
	newCmd.Flags().String("ui", "", "UI kit to prepare (available: react)")
	newCmd.Flags().Bool("skip-frontend", false, "Defer frontend installation and build")
	c.uiCommands(root)
	opts := installer.Options{}
	install := command(root, "app", "install", "Install core into an existing Goravel application", "", []string{"install --dry-run", "install --dir ./store --version v0.6.0"}, cobra.NoArgs, func(cmd *cobra.Command, args []string) error {
		opts.Out = io.Discard
		if opts.DryRun || c.verbose > 0 && !c.quiet {
			opts.Out = clioutput.Stream(c.out)
		}
		return c.step("Installing core", func() error {
			return clioutput.Capture(opts.Out, func(out io.Writer) error {
				opts.Out = out
				return installer.Install(opts)
			})
		})
	})
	f := install.Flags()
	f.StringVar(&opts.Dir, "dir", ".", "Application directory")
	f.StringVar(&opts.Version, "version", "latest", "Core version to install")
	f.StringVar(&opts.Replace, "replace", "", "Use a local core checkout")
	f.BoolVar(&opts.DryRun, "dry-run", false, "Show the installation plan")
	for _, op := range []string{"add", "remove"} {
		desc := "Install packages in an application"
		label := "Installing packages"
		if op == "remove" {
			desc = "Remove packages from an application"
			label = "Removing packages"
		}
		cmd := command(root, "app", op+" <package>...", desc, "package   Package key or module reference", []string{op + " defender", op + " tenancy --dir ./store"}, cobra.MinimumNArgs(1), step(label, func(args []string) error { return packageCommand(op, args) }))
		cmd.Flags().String("dir", ".", "Application directory")
		if op == "add" {
			cmd.Flags().String("group", "", "Group for each newly installed package (default: flat)")
		}
	}
	up := command(root, "app", "upgrade", "Upgrade the application's core dependency and published files", "", []string{"upgrade --to v0.6.0 --dry-run", "upgrade --to v0.6.0"}, cobra.NoArgs, step("Upgrading application", upgradeApp))
	up.Flags().String("to", "", "Target core version")
	up.Flags().String("dir", ".", "Application directory")
	up.Flags().Bool("dry-run", false, "Show the upgrade plan")
	pkg := command(root, "packages", "new-package <key>", "Scaffold a standalone module package", "key   New package key", []string{"new-package notes", "new-package console --installation"}, cobra.ExactArgs(1), step("Creating package", newPackage))
	f = pkg.Flags()
	f.Bool("installation", false, "Generate a platform package for the installation realm (default: tenant realm)")
	f.String("org", "gorazana", "GitHub organization")
	f.String("dir", "", "Destination directory (defaults to the package key)")
	major := command(root, "packages", "upgrade-package", "Migrate the package through core release rules", "", []string{"upgrade-package --to v0.7.0", "upgrade-package --to v2"}, cobra.NoArgs, step("Upgrading package", upgradePackage))
	major.Flags().String("to", "", "Required full 0.x release or explicit future module major")
	major.Flags().String("baseline-dir", "", "Package architecture baseline directory (default testing/archtest/baseline)")
	bench := command(root, "bench", "testbench", "Manage a disposable package test application", "", []string{"testbench init", "testbench test ."}, cobra.NoArgs, func(cmd *cobra.Command, args []string) error { return cmd.Help() })
	for _, spec := range []struct {
		use, desc, argument, first, second string
		args                               cobra.PositionalArgs
	}{
		{"init", "Create a marked test application", "", "init", "init --core ../core", cobra.NoArgs},
		{"add <checkout>...", "Link one or more local packages", "checkout   Local package directory", "add .", "add ../defender ../tenancy", cobra.MinimumNArgs(1)},
		{"test <checkout>", "Run a package's checks in the test application", "checkout   Local package directory", "test .", "test ../defender --dir ./bench", cobra.ExactArgs(1)},
		{"serve", "Serve the test application on localhost", "", "serve", "serve --dir ./bench", cobra.NoArgs},
		{"reset", "Remove the marked test application", "", "reset", "reset --dir ./bench", cobra.NoArgs},
	} {
		name := strings.Fields(spec.use)[0]
		cmd := command(bench, "", spec.use, spec.desc, spec.argument, []string{"testbench " + spec.first, "testbench " + spec.second}, spec.args, step("Test bench "+name, func(args []string) error { return testbench.Run(append([]string{name}, args...)) }))
		cmd.Flags().String("dir", ".testbench/app", "Test application directory")
		if name == "init" {
			cmd.Flags().String("core", "", "Use a local core checkout")
			cmd.Flags().String("version", "latest", "Core version to install")
		}
	}
	for _, spec := range []struct {
		name, desc string
		commands   [][]string
	}{
		{"migrate", "Run pending application migrations", [][]string{{"go", "run", ".", "artisan", "migrate"}}},
	} {
		cmd := command(root, "app", spec.name, spec.desc, "", []string{spec.name, spec.name + " --dir ./store"}, cobra.NoArgs, func(cmd *cobra.Command, args []string) error {
			dir, _ := cmd.Flags().GetString("dir")
			for _, argv := range spec.commands {
				err := c.step(strings.Join(argv, " "), func() error {
					child := clioutput.CommandContext(cmd.Context(), argv[0], argv[1:]...)
					child.Dir = dir
					if err := clioutput.Run(child); err != nil {
						return fmt.Errorf("%s: %w", strings.Join(argv, " "), err)
					}
					return nil
				})
				if err != nil {
					return err
				}
			}
			return nil
		})
		cmd.Flags().String("dir", ".", "Application directory")
		cmd.Hidden = true
	}
}
