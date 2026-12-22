package cli_service

import (
	"github.com/raiashpanda007/orbit/internal/daemon"
	master_cli "github.com/raiashpanda007/orbit/internal/daemon/master/cli"
)

func StartCliService(daemonState *daemon.Daemon) {
	if daemonState.Role == "master" {
		master_cli.InitMasterCLIService(daemonState)
	} else if daemonState.Role == "worker" {
		daemonState.Log.Info("WORKER CLI SERVICE WAS CALLED ")
	}
}
