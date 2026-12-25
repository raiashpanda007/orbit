package commands

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/raiashpanda007/orbit/internal/cli/client"
)

func newNodesDelete(app *App) *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:   "delete <node-id>",
		Short: "Stop a node's worker and wipe its data",
		Long: `Stop a node's worker and wipe its data. This can't be undone.
The node id can be the short one from "orbit nodes list".

You are asked to confirm first, unless you pass --yes.`,
		Example: `  orbit nodes delete 8b1e6c52
  orbit nodes delete 8b1e6c52 --yes`,
		Args: nodeIDArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			node, err := app.Client.Node(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			if !yes {
				question := fmt.Sprintf("This stops the daemon on %s (%s). It can't be undone.\nDelete this node?", node.NAME, node.ID)
				ok, err := app.UI.Confirm(cmd.Context(), cmd.InOrStdin(), question)
				if err != nil {
					return err
				}
				if !ok {
					return errors.New("cancelled")
				}
			}

			err = app.Client.DeleteNode(cmd.Context(), node.ID)
			if errors.Is(err, client.ErrDeleteNotConfirmed) {
				app.UI.Info(fmt.Sprintf(`Node %s was removed from the master, but the master couldn't stop its worker.
Stop it yourself on the worker machine (%s): stop orbitd, then delete ~/.orbit/worker.json.`, node.NAME, node.IP))
				return nil
			}
			if err != nil {
				return err
			}
			app.UI.Success(fmt.Sprintf("Node %s deleted", node.NAME))
			return nil
		},
	}

	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask for confirmation")
	return cmd
}
