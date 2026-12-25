package commands

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/raiashpanda007/orbit/internal/cli/client"
)

func newWorkerUpdate(app *App) *cobra.Command {
	var edit nodeEditFlags

	cmd := &cobra.Command{
		Use:   "update",
		Short: "Change this worker's name, limits or metadata",
		Long: `Change the name, limits or metadata of the worker on this machine.
Only the flags you give are changed.

The worker saves the change, then sends it to its master. If the master can't be
reached, the change stays on the worker and the master gets it when the worker restarts.
A limit can't be higher than the machine's capacity.`,
		Example: `  orbit worker update --name build-box
  orbit worker update --cpu 2 --memory 4GiB
  orbit worker update --metadata gpu,rack-1
  orbit worker update --metadata ""`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			update, err := edit.update(cmd)
			if err != nil {
				return err
			}

			_, err = app.Worker.Update(cmd.Context(), update)
			switch {
			case errors.Is(err, client.ErrMasterNotUpdated):
				app.UI.Info("Saved on this worker, but its master couldn't be reached. The master gets the change when this worker restarts.")
			case err != nil:
				return err
			default:
				app.UI.Success("Worker updated")
			}

			// Read back, so the port and the master's status are current.
			info, err := app.Worker.Info(cmd.Context())
			if err != nil {
				return err
			}
			return app.UI.Worker(info)
		},
	}

	edit.register(cmd)
	return cmd
}
