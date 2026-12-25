package commands

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/raiashpanda007/orbit/internal/cli/client"
)

func newWorkerDelete(app *App) *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:   "delete",
		Short: "Remove the worker on this machine from its master, wipe its data and stop it",
		Long: `Remove the worker on this machine from its master, wipe ~/.orbit and stop orbitd.
This can't be undone. Everything in ~/.orbit is wiped, including a master's data
if a master also runs on this machine.

You are asked to confirm first, unless you pass --yes.`,
		Example: `  orbit worker delete
  orbit worker delete --yes`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			info, err := app.Worker.Info(cmd.Context())
			if err != nil {
				return err
			}
			node, master := info.Node, info.MasterInfo

			question := fmt.Sprintf("This wipes ~/.orbit on this machine and stops orbitd (worker %s, %s). It can't be undone.\nDelete this worker?", node.NAME, node.ID)
			if master.ID != "" {
				question = fmt.Sprintf("This removes worker %s (%s) from master %s, wipes ~/.orbit on this machine and stops orbitd. It can't be undone.\nDelete this worker?", node.NAME, node.ID, master.NAME)
			}
			if err := confirm(cmd, app, yes, question); err != nil {
				return err
			}

			err = app.Worker.Delete(cmd.Context())
			if errors.Is(err, client.ErrMasterNotTold) {
				app.UI.Info(fmt.Sprintf(`Worker %s was wiped and stopped, but its master %s (%s) couldn't be told.
Remove it there with "orbit nodes delete %s" on the master's machine.`, node.NAME, master.NAME, master.IP, node.ID))
				return nil
			}
			if err != nil {
				return err
			}
			app.UI.Success(fmt.Sprintf("Worker %s deleted", node.NAME))
			return nil
		},
	}

	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask for confirmation")
	return cmd
}
