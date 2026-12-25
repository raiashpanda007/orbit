package commands

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

func newNodesKill(app *App) *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:   "kill <node-id>",
		Short: "Stop a node's worker, keeping its data",
		Long: `Stop a node's worker. Its data and its place on the master are kept,
so it rejoins when you start orbitd on that machine again.
The node id can be the short one from "orbit nodes list".

You are asked to confirm first, unless you pass --yes.`,
		Example: `  orbit nodes kill 8b1e6c52
  orbit nodes kill 8b1e6c52 --yes`,
		Args: nodeIDArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			node, err := app.Client.Node(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			if !yes {
				question := fmt.Sprintf("This stops the daemon on %s (%s). Starting it again needs that machine (%s).\nKill this node?", node.NAME, node.ID, node.IP)
				ok, err := app.UI.Confirm(cmd.Context(), cmd.InOrStdin(), question)
				if err != nil {
					return err
				}
				if !ok {
					return errors.New("cancelled")
				}
			}

			if err := app.Client.KillNode(cmd.Context(), node.ID); err != nil {
				return err
			}
			app.UI.Success(fmt.Sprintf("Node %s killed. Start orbitd on %s to bring it back", node.NAME, node.IP))
			return nil
		},
	}

	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask for confirmation")
	return cmd
}
