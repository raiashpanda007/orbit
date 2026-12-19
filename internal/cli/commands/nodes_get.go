package commands

import "github.com/spf13/cobra"

func newNodesGet(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "get <node-id>",
		Short: "Show one node in full",
		Long:  `Show one node in full. The node id can be the short one from "orbit nodes list".`,
		Example: `  orbit nodes get 8b1e6c52
  orbit nodes get 8b1e6c52 -o json`,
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
