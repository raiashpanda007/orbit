package commands

import (
	"github.com/spf13/cobra"

	"github.com/raiashpanda007/orbit/internal/cli/ui"
)

func newNodesDiscover(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "discover",
		Short: "Look for new workers on the network",
		Long: `Look for new workers on the network and pair with them. Takes about 12 seconds.

Only workers that are advertising are found. A worker advertises for 60 seconds
after it starts, or until a master contacts it.`,
		Example: `  orbit nodes discover`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app.UI.Info("Looking for workers on the network, about 12s...")
			nodes, err := app.Client.DiscoverNodes(cmd.Context())
			if err != nil {
				return err
			}
			if len(nodes) > 0 {
				app.UI.Success(ui.Count(len(nodes), "new node") + " found")
			}
			return app.UI.Nodes(nodes, "No new nodes found.")
		},
	}
}
