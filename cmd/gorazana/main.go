// Command gorazana creates and maintains Gorazana applications and packages.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/gorazana/core/cmd/gorazana/internal/cliterm"
	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/corecompat"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"golang.org/x/term"
)

type console struct {
	in                           io.Reader
	out, err                     io.Writer
	interactive, terminal        bool
	quiet, noANSI, noInteraction bool
	verbose                      int
	version                      string
}

func version() string {
	info, _ := debug.ReadBuildInfo()
	if v := buildVersion(info); v != "" {
		return v
	}
	return corecompat.DevelopmentVersion
}

func main() {
	cliterm.Restore()
	c := &console{in: os.Stdin, out: os.Stdout, err: os.Stderr, interactive: term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())), terminal: term.IsTerminal(int(os.Stdout.Fd())), version: version()}
	ctx, stop := interruptContext(context.Background())
	defer stop()
	if err := c.root().ExecuteContext(ctx); err != nil {
		c.printError(err, os.Args[1:], term.IsTerminal(int(os.Stderr.Fd())))
		os.Exit(1)
	}
}

func (c *console) title() string {
	return fmt.Sprintf("Gorazana CLI %s (core %s, Goravel 1.18.0)", c.version, c.version)
}

func (c *console) style(s string, color lipgloss.Color) string {
	if _, set := os.LookupEnv("NO_COLOR"); set || c.noANSI || !c.terminal {
		return s
	}
	return lipgloss.NewRenderer(c.out).NewStyle().Bold(true).Foreground(color).Render(s)
}

func (c *console) step(label string, perform func() error) error {
	start := time.Now()
	if !c.quiet {
		fmt.Fprintln(c.out, c.style("…", "6"), label)
	}
	err := perform()
	if !c.quiet {
		mark := c.style("✓", "2")
		if err != nil {
			mark = c.style("✗", "1")
		}
		fmt.Fprintf(c.out, "%s %s (%s)\n", mark, label, time.Since(start).Round(time.Millisecond))
	}
	return err
}

func (c *console) root() *cobra.Command {
	root := &cobra.Command{Use: "gorazana", Short: c.title(), Version: c.version, TraverseChildren: true, SilenceUsage: true, SilenceErrors: true, Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error { return cmd.Help() }}
	root.PersistentPreRun = func(cmd *cobra.Command, args []string) {
		_, noColor := os.LookupEnv("NO_COLOR")
		clioutput.Configure(&clioutput.Settings{Context: cmd.Context(), Out: c.out, Err: c.err, Quiet: c.quiet, Verbosity: c.verbose, NoColor: noColor || c.noANSI || !c.terminal, NoInteraction: c.noInteraction || !c.interactive})
	}
	root.SetOut(c.out)
	root.SetErr(c.err)
	root.SetIn(c.in)
	root.SetVersionTemplate(c.title() + "\n")
	root.PersistentFlags().BoolP("version", "V", false, "Print the CLI and core versions")
	root.PersistentFlags().BoolP("help", "h", false, "Show command help")
	flags := root.PersistentFlags()
	flags.BoolVarP(&c.quiet, "quiet", "q", false, "Suppress progress output")
	flags.CountVarP(&c.verbose, "verbose", "v", "Show subprocess output (-vv adds commands, -vvv adds paths)")
	flags.BoolVar(&c.noANSI, "no-ansi", false, "Disable ANSI styling")
	flags.BoolVarP(&c.noInteraction, "no-interaction", "n", false, "Disable interactive prompts")
	root.AddGroup(&cobra.Group{ID: "app", Title: "App"}, &cobra.Group{ID: "run", Title: "Run"}, &cobra.Group{ID: "build", Title: "Build"}, &cobra.Group{ID: "packages", Title: "Packages"}, &cobra.Group{ID: "bench", Title: "Test bench"}, &cobra.Group{ID: "self", Title: "Self"}, &cobra.Group{ID: "other", Title: "Other"})
	root.SetHelpCommandGroupID("other")
	root.CompletionOptions.DisableDefaultCmd = true
	c.operations(root)
	c.runCommands(root)
	c.buildCommands(root)
	c.utilities(root)
	help := &cobra.Command{GroupID: "other", Annotations: map[string]string{"arguments": "command   Command path (defaults to root)"}, Use: "help [command ...]", Short: "Read help for a command", Example: "  gorazana help new\n  gorazana help testbench init", RunE: func(cmd *cobra.Command, args []string) error {
		target, rest, err := root.Find(args)
		if err != nil {
			return err
		}
		if len(rest) > 0 {
			return fmt.Errorf("unknown help topic %q", strings.Join(args, " "))
		}
		return target.Help()
	}}
	root.SetHelpCommand(help)
	root.InitDefaultHelpCmd()
	root.Example = "  gorazana new store\n  gorazana testbench init"
	for _, cmd := range root.Commands() {
		installVersionFlag(cmd, c)
	}
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) { c.help(cmd) })
	return root
}

// Commands that select a dependency with --version keep that local option.
func installVersionFlag(cmd *cobra.Command, c *console) {
	flagName := "version"
	if f := cmd.LocalNonPersistentFlags().Lookup("version"); f != nil {
		flagName = "cli-version"
		cmd.Flags().BoolP(flagName, "V", false, "Print the CLI and core versions")
	}
	args, run := cmd.Args, cmd.RunE
	versionRequested := func(cmd *cobra.Command) bool {
		local, _ := cmd.Flags().GetBool(flagName)
		global, _ := cmd.Root().PersistentFlags().GetBool("version")
		return local || global
	}
	cmd.Args = func(cmd *cobra.Command, values []string) error {
		if versionRequested(cmd) || args == nil {
			return nil
		}
		return args(cmd, values)
	}
	cmd.RunE = func(cmd *cobra.Command, values []string) error {
		if versionRequested(cmd) {
			fmt.Fprintln(c.out, c.title())
			return nil
		}
		return run(cmd, values)
	}
	for _, child := range cmd.Commands() {
		installVersionFlag(child, c)
	}
}

func (c *console) help(cmd *cobra.Command) {
	root := cmd.Root()
	title := cmd.Short
	if cmd == root {
		title = c.title()
	}
	fmt.Fprintln(c.out, c.style(title, "6"))
	usage := cmd.UseLine()
	if cmd.HasAvailableSubCommands() {
		usage += " [command]"
	}
	fmt.Fprintf(c.out, "\nUsage\n  %s\n", usage)
	if cmd.Long != "" {
		fmt.Fprintln(c.out, "\n"+cmd.Long)
	}
	if args := cmd.Annotations["arguments"]; args != "" {
		fmt.Fprintln(c.out, "\nArguments\n  "+args)
	}
	cmd.InitDefaultHelpFlag()
	if flags := cmd.LocalFlags(); flags.HasAvailableFlags() {
		fmt.Fprintln(c.out, "\nOptions")
		fmt.Fprint(c.out, flags.FlagUsages())
	}
	if cmd != root {
		if globals := cmd.InheritedFlags(); globals.HasAvailableFlags() {
			fmt.Fprintln(c.out, "\nGlobal options")
			fmt.Fprint(c.out, globals.FlagUsages())
		}
	}
	if cmd.HasAvailableSubCommands() {
		fmt.Fprintln(c.out, "\nAvailable commands")
		if cmd == root {
			for _, group := range cmd.Groups() {
				fmt.Fprintln(c.out, "\n"+group.Title)
				for _, sub := range cmd.Commands() {
					if sub.GroupID == group.ID && !sub.Hidden {
						fmt.Fprintf(c.out, "  %-17s %s\n", sub.Name(), sub.Short)
					}
				}
			}
		} else {
			for _, sub := range cmd.Commands() {
				if !sub.Hidden {
					fmt.Fprintf(c.out, "  %-17s %s\n", sub.Name(), sub.Short)
				}
			}
		}
	}
	if cmd.Example != "" {
		fmt.Fprintln(c.out, "\nExamples\n"+cmd.Example)
	}
}

func forward(cmd *cobra.Command, args []string) []string {
	result := append([]string(nil), args...)
	cmd.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
		if f.Changed && f.Name != "help" {
			result = append(result, "--"+f.Name+"="+f.Value.String())
		}
	})
	return result
}

func hasCommandFlags(cmd *cobra.Command) bool {
	for current := cmd; current != nil; current = current.Parent() {
		if current.Flags().NFlag() > 0 || current.PersistentFlags().NFlag() > 0 {
			return true
		}
	}
	return false
}
