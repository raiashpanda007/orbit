package commands

import (
	"errors"

	"github.com/spf13/cobra"
)

// NewWorker is the "worker" group, for the worker daemon on this machine; on its own it prints help.
func NewWorker(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "worker",
		Short: "Show, update, kill, shut down or delete the worker on this machine",
		Long: `Manage the orbitd worker running on this machine, over ~/.orbit/worker.sock.
To manage workers from the master's machine, use "orbit nodes".`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	cmd.AddCommand(
		newWorkerStatus(app),
		newWorkerUpdate(app),
		newWorkerKill(app),
		newWorkerShutdown(app),
		newWorkerDelete(app),
	)
	return cmd
}

// confirm asks question unless yes is set; a no stops the command.
func confirm(cmd *cobra.Command, app *App, yes bool, question string) error {
	if yes {
		return nil
	}
	ok, err := app.UI.Confirm(cmd.Context(), cmd.InOrStdin(), question)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("cancelled")
	}
	return nil
}
