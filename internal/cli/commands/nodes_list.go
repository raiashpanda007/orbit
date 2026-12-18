package commands

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/raiashpanda007/orbit/internal/types"
)

func newNodesList(app *App) *cobra.Command {
	var status string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the nodes saved on the master",
		Example: `  orbit nodes list
  orbit nodes list --status ONLINE
  orbit nodes list -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			want := types.STATUS(strings.ToUpper(status))
			if status != "" && !want.IsValid() {
				return fmt.Errorf("invalid status %q: must be ONLINE, NO_RESP, OFFLINE or UNKNOWN", status)
			}

			nodes, err := app.Client.Nodes(cmd.Context())
			if err != nil {
				return err
			}

			// "No nodes yet" would be wrong if the filter hid them.
			empty := `No nodes yet. Run "orbit nodes discover" to find workers.`
			if status != "" && len(nodes) > 0 {
				empty = fmt.Sprintf("No nodes with status %s.", want)
				nodes = slices.DeleteFunc(nodes, func(n types.NODE) bool { return n.Status != want })
			}
			return app.UI.Nodes(nodes, empty)
		},
	}

	cmd.Flags().StringVar(&status, "status", "", "only nodes with this status: ONLINE, NO_RESP, OFFLINE, UNKNOWN")
	return cmd
}
