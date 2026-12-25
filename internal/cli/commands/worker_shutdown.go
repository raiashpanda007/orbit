package commands

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newWorkerShutdown(app *App) *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:   "shutdown",
		Short: "Stop the worker on this machine, keeping its data",
		Long: `Stop the orbitd worker on this machine. Its data and its place on the master
are kept, so it rejoins when you start "orbitd worker" again.
Until then the master shows it as NO_RESP, then OFFLINE.

You are asked to confirm first, unless you pass --yes.`,
		Example: `  orbit worker shutdown
  orbit worker shutdown --yes`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			info, err := app.Worker.Info(cmd.Context())
			if err != nil {
				return err
			}

			question := fmt.Sprintf("This stops orbitd on this machine (worker %s, %s).\nShut down this worker?", info.Node.NAME, info.Node.ID)
			if err := confirm(cmd, app, yes, question); err != nil {
				return err
			}

			if err := app.Worker.Shutdown(cmd.Context()); err != nil {
				return err
			}
			app.UI.Success(fmt.Sprintf(`Worker %s shut down. Start it again with "orbitd worker"`, info.Node.NAME))
			return nil
		},
	}

	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask for confirmation")
	return cmd
}
