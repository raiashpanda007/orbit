package commands

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/raiashpanda007/orbit/internal/cli/client"
	"github.com/raiashpanda007/orbit/internal/cli/ui"
)

func newNodesUpdate(app *App) *cobra.Command {
	var (
		name            string
		cpu             float64
		memory, storage sizeValue
		metadata        []string
	)

	cmd := &cobra.Command{
		Use:   "update <node-id>",
		Short: "Change a node's name, limits or metadata",
		Long: `Change a node's name, limits or metadata. Only the flags you give are changed.

The worker gets the change first; if it doesn't accept it, nothing is saved.
A limit can't be higher than the machine's capacity.`,
		Example: `  orbit nodes update 8b1e6c52-7d0f-4c1e-9a55-0f6f3f1d2a77 --name build-box
  orbit nodes update 8b1e6c52-7d0f-4c1e-9a55-0f6f3f1d2a77 --cpu 2 --memory 4GiB
  orbit nodes update 8b1e6c52-7d0f-4c1e-9a55-0f6f3f1d2a77 --metadata gpu,rack-1
  orbit nodes update 8b1e6c52-7d0f-4c1e-9a55-0f6f3f1d2a77 --metadata ""`,
		Args: nodeIDArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			var update client.NodeUpdate
			changed := false
			// Only flags the user gave are sent, so "--cpu 0" still reaches the master's check.
			set := func(flag string, apply func()) {
				if cmd.Flags().Changed(flag) {
					apply()
					changed = true
				}
			}
			set("name", func() { update.Name = &name })
			set("cpu", func() { update.TotalCPU = &cpu })
			set("memory", func() { update.TotalMemory = (*uint64)(&memory) })
			set("storage", func() { update.TotalStorage = (*uint64)(&storage) })
			set("metadata", func() { update.Metadata = metadata })
			if !changed {
				return errors.New("nothing to update: give at least one of --name, --cpu, --memory, --storage, --metadata")
			}

			node, err := app.Client.UpdateNode(cmd.Context(), args[0], update)
			if err != nil {
				return err
			}
			app.UI.Success("Node updated")
			return app.UI.Node(node)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&name, "name", "", "new name")
	flags.Float64Var(&cpu, "cpu", 0, "CPU cores Orbit may use")
	flags.Var(&memory, "memory", "memory Orbit may use, such as 512MiB or 4GiB (a plain number is bytes)")
	flags.Var(&storage, "storage", "storage Orbit may use, such as 50GiB (a plain number is bytes)")
	flags.StringSliceVar(&metadata, "metadata", nil, `comma-separated labels; replaces the whole list, "" clears it`)
	return cmd
}

// sizeValue is a flag that reads sizes such as 4GiB into bytes.
type sizeValue uint64

func (s *sizeValue) Set(value string) error {
	bytes, err := ui.ParseSize(value)
	if err != nil {
		return err
	}
	*s = sizeValue(bytes)
	return nil
}

func (s *sizeValue) String() string {
	if *s == 0 {
		return "" // keeps "(default 0)" out of the help
	}
	return ui.FormatSize(uint64(*s))
}

func (s *sizeValue) Type() string { return "size" }
