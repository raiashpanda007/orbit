// Package cli builds the orbit command-line interface.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/raiashpanda007/orbit/internal/cli/client"
	"github.com/raiashpanda007/orbit/internal/cli/commands"
	"github.com/raiashpanda007/orbit/internal/cli/ui"
	"github.com/raiashpanda007/orbit/internal/logger"
)

// globals holds the global flag values and the logger built from them.
type globals struct {
	output    string
	logLevel  string
	logOutput string
	logFile   string

	log *logger.Logger
}

// Execute runs the orbit CLI with args and returns the process exit code.
// ctx is the root context; it is cancelled on SIGINT/SIGTERM.
func Execute(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	g := &globals{}
	defer func() {
		if err := g.log.Close(); err != nil {
			fmt.Fprintf(stderr, "Error: close log file: %v\n", err)
		}
	}()

	app := &commands.App{UI: ui.New(stdout, stderr)}
	root := newRootCmd(g, app)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)

	if err := root.ExecuteContext(ctx); err != nil {
		app.UI.Error(err, hintFor(err))
		return 1
	}
	return 0
}

func newRootCmd(g *globals, app *commands.App) *cobra.Command {
	defaultLogFile, err := logger.DefaultFilePath("orbit")
	if err != nil {
		defaultLogFile = "" // --log-file must then be given for file/both output
	}

	cmd := &cobra.Command{
		Use:   "orbit",
		Short: "Manage the machines on your local network as one cloud",
		Long: `Orbit connects machines on the same local network and manages them as
one computing environment. A master node discovers and coordinates worker
nodes; the orbit CLI talks to the orbitd master or worker running on this machine.`,
		SilenceUsage:  true,
		SilenceErrors: true, // Execute prints them, with a hint
		Args:          cobra.NoArgs,
		// Having a RunE makes cobra run PersistentPreRunE, so the global flags
		// are validated on a bare `orbit`.
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			return setup(cmd, g, app)
		},
	}

	flags := cmd.PersistentFlags()
	flags.StringVarP(&g.output, "output", "o", string(ui.FormatTable), "result format: table, json")
	flags.StringVar(&g.logLevel, "log-level", "warn", "log level: debug, info, warn, error")
	flags.StringVar(&g.logOutput, "log-output", string(logger.OutputConsole), "log output: console, file, both")
	flags.StringVar(&g.logFile, "log-file", defaultLogFile, "log file path, used when --log-output is file or both")

	cmd.AddCommand(commands.NewStatus(app), commands.NewNodes(app), commands.NewWorker(app))
	return cmd
}

// setup checks the global flags, then builds the logger and the client.
func setup(cmd *cobra.Command, g *globals, app *commands.App) error {
	format, err := ui.ParseFormat(g.output)
	if err != nil {
		return err
	}
	app.UI.Format = format

	output, err := logger.ParseOutput(g.logOutput)
	if err != nil {
		return err
	}
	log, err := logger.New(logger.Config{
		Level:    g.logLevel,
		Output:   output,
		FilePath: g.logFile,
		Console:  cmd.ErrOrStderr(),
	})
	if err != nil {
		return err
	}
	g.log = log
	log.Debug("logger ready", "log_level", g.logLevel, "log_output", output, "log_file", g.logFile)

	app.Client = client.New(log.Logger)
	app.Worker = client.NewWorker(log.Logger)
	return nil
}

// hintFor says what to do about an error, or "" if there is nothing useful to add.
func hintFor(err error) string {
	if errors.Is(err, client.ErrNotRunning) {
		return `start it with "orbitd master"`
	}
	if errors.Is(err, client.ErrWorkerNotRunning) {
		return `start it with "orbitd worker"`
	}
	if errors.Is(err, ui.ErrNoTerminal) {
		return "pass --yes to go ahead without being asked"
	}
	if _, ok := errors.AsType[*client.NodeNotFoundError](err); ok {
		return `see the node ids with "orbit nodes list"`
	}
	return ""
}
