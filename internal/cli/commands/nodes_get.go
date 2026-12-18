package commands

import "github.com/spf13/cobra"

func newNodesGet(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "get <node-id>",
		Short: "Show one node in full",
		Example: `  orbit nodes get 8b1e6c52-7d0f-4c1e-9a55-0f6f3f1d2a77
  orbit nodes get 8b1e6c52-7d0f-4c1e-9a55-0f6f3f1d2a77 -o json`,
		Args: nodeIDArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			node, err := app.Client.Node(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return app.UI.Node(node)
		},
	}
}
