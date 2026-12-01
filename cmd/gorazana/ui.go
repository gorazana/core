package main

import (
	"fmt"

	"github.com/gorazana/core/internal/appui"
	"github.com/gorazana/core/internal/clioutput"
	"github.com/spf13/cobra"
)

var installUI = appui.Use

func (c *console) uiCommands(root *cobra.Command) {
	ui := command(root, "app", "ui", "Select an application UI kit", "", []string{"ui use react", "ui use react --dir ./store"}, cobra.NoArgs, func(cmd *cobra.Command, args []string) error { return cmd.Help() })
	use := command(ui, "", "use <kit>", "Install and verify the pinned UI kit", "kit   UI kit selector (available: react)", []string{"ui use react", "ui use react --dir ./store"}, cobra.ExactArgs(1), func(cmd *cobra.Command, args []string) error {
		if _, err := appui.Select(args[0]); err != nil {
			return err
		}
		dir, _ := cmd.Flags().GetString("dir")
		var result appui.Result
		if err := c.step("Preparing React UI", func() error {
			var err error
			result, err = installUI(cmd.Context(), appui.Options{Dir: dir, Kit: args[0], Output: clioutput.Writer()})
			return err
		}); err != nil {
			return err
		}
		if result.Changed {
			fmt.Fprintf(c.out, "React UI ready in %s (candidate %s).\n", dir, result.Commit)
		} else {
			fmt.Fprintf(c.out, "React UI already matches candidate %s in %s.\n", result.Commit, dir)
		}
		return nil
	})
	use.Long = "Resolves the published React integration candidate to one immutable Git commit for npm/pnpm and Go. The application records the kit contract and managed file hashes in gorazana.ui.lock.json. Local edits require an explicit reconciliation before installation."
	use.Flags().String("dir", ".", "Application directory")
}
