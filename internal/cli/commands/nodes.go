package commands

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// NewNodes is the "nodes" group; on its own it prints help.
func NewNodes(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "nodes",
		Short: "List, inspect, update, kill, delete and discover worker nodes",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(
		newNodesList(app),
		newNodesGet(app),
		newNodesUpdate(app),
		newNodesKill(app),
		newNodesDelete(app),
		newNodesDiscover(app),
	)
	return cmd
}

// nodeIDArg accepts exactly one node ID.
func nodeIDArg(cmd *cobra.Command, args []string) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return fmt.Errorf("%q needs exactly one node id", cmd.CommandPath())
	}
	return nil
}
