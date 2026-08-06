package main

import "github.com/spf13/cobra"

func newRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "skillc",
		Short:         "Compile Claude Code skill templates into project instances",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmd.AddCommand(newVersionCmd())
	cmd.AddCommand(newRenderCmd())
	cmd.AddCommand(newCheckCmd())
	cmd.AddCommand(newDiffCmd())
	return cmd
}
