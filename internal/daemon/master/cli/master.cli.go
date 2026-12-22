package master_cli

import (
	"github.com/raiashpanda007/orbit/internal/daemon"
	master_routes "github.com/raiashpanda007/orbit/internal/daemon/master/routes"
	"github.com/raiashpanda007/orbit/internal/utils"
)

const MASTER_CLI_SOCKET_FILE_PATH string = ".orbit/master.sock"

func InitMasterCLIService(daemonState *daemon.Daemon) {
	masterCliRouter := master_routes.MasterCliWorkerRouter(daemonState)

	go utils.StartServerOnSockFile(daemonState, masterCliRouter, MASTER_CLI_SOCKET_FILE_PATH)

}
