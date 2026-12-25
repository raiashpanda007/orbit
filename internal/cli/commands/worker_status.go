package commands

import "github.com/spf13/cobra"

func newWorkerStatus(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the worker on this machine and the master it is paired with",
		Example: `  orbit worker status
  orbit worker status -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			info, err := app.Worker.Info(cmd.Context())
			if err != nil {
				return err
			}
			return app.UI.Worker(info)
		},
	}
}
