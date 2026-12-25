package commands

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/raiashpanda007/orbit/internal/cli/client"
	"github.com/raiashpanda007/orbit/internal/cli/ui"
)

func newNodesUpdate(app *App) *cobra.Command {
	var edit nodeEditFlags

	cmd := &cobra.Command{
		Use:   "update <node-id>",
		Short: "Change a node's name, limits or metadata",
		Long: `Change a node's name, limits or metadata. Only the flags you give are changed.
The node id can be the short one from "orbit nodes list".

The worker gets the change first; if it doesn't accept it, nothing is saved.
A limit can't be higher than the machine's capacity.`,
		Example: `  orbit nodes update 8b1e6c52 --name build-box
  orbit nodes update 8b1e6c52 --cpu 2 --memory 4GiB
  orbit nodes update 8b1e6c52 --metadata gpu,rack-1
  orbit nodes update 8b1e6c52 --metadata ""`,
		Args: nodeIDArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			update, err := edit.update(cmd)
			if err != nil {
				return err
			}

			node, err := app.Client.UpdateNode(cmd.Context(), args[0], update)
			if err != nil {
				return err
			}
			app.UI.Success("Node updated")
			return app.UI.Node(node)
		},
	}

	edit.register(cmd)
	return cmd
}

// nodeEditFlags are the flags of a node edit, shared by "nodes update" and "worker update".
type nodeEditFlags struct {
	name            string
	cpu             float64
	memory, storage sizeValue
	metadata        []string
}

func (f *nodeEditFlags) register(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVar(&f.name, "name", "", "new name")
	flags.Float64Var(&f.cpu, "cpu", 0, "CPU cores Orbit may use")
	flags.Var(&f.memory, "memory", "memory Orbit may use, such as 512MiB or 4GiB (a plain number is bytes)")
	flags.Var(&f.storage, "storage", "storage Orbit may use, such as 50GiB (a plain number is bytes)")
	flags.StringSliceVar(&f.metadata, "metadata", nil, `comma-separated labels; replaces the whole list, "" clears it`)
}

// update builds the edit from the flags the user gave; none given is an error.
func (f *nodeEditFlags) update(cmd *cobra.Command) (client.NodeUpdate, error) {
	var update client.NodeUpdate
	changed := false
	// Only flags the user gave are sent, so "--cpu 0" still reaches the daemon's check.
	set := func(flag string, apply func()) {
		if cmd.Flags().Changed(flag) {
			apply()
			changed = true
		}
	}
	set("name", func() { update.Name = &f.name })
	set("cpu", func() { update.TotalCPU = &f.cpu })
	set("memory", func() { update.TotalMemory = (*uint64)(&f.memory) })
	set("storage", func() { update.TotalStorage = (*uint64)(&f.storage) })
	set("metadata", func() { update.Metadata = f.metadata })
	if !changed {
		return update, errors.New("nothing to update: give at least one of --name, --cpu, --memory, --storage, --metadata")
	}
	return update, nil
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
