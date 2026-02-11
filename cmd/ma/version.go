package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

var (
	version = "dev"
	commit  = "none"
)

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "version",
		Short:   "Print version information",
		GroupID: "setup",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("ma %s (%s)\n", version, commit)
		},
	}
}
