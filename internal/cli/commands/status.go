package commands

import "github.com/spf13/cobra"

func NewStatus(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the master on this machine and how many nodes it has",
		Example: `  orbit status
  orbit status -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			info, nodes, err := app.Client.Master(cmd.Context())
			if err != nil {
				return err
			}
			return app.UI.Master(info, nodes)
		},
	}
}
