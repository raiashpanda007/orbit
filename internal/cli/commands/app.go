// Package commands holds the orbit commands: each one reads flags, calls the client and hands the result to the UI.
package commands

import (
	"github.com/raiashpanda007/orbit/internal/cli/client"
	"github.com/raiashpanda007/orbit/internal/cli/ui"
)

// App is what every command needs. Client is set once the global flags are read.
type App struct {
	Client *client.Client
	UI     *ui.UI
}
