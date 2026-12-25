package worker_cli

import (
	"github.com/raiashpanda007/orbit/internal/daemon"
	worker_routes "github.com/raiashpanda007/orbit/internal/daemon/worker/routes"
	"github.com/raiashpanda007/orbit/internal/utils"
)

const WORKER_CLI_SOCKET_FILE_PATH string = ".orbit/worker.sock"

func InitWorkerCLI(daemonState *daemon.Daemon) {
	workerCliRouter := worker_routes.WorkerCli(daemonState)

	go utils.StartServerOnSockFile(daemonState, workerCliRouter, WORKER_CLI_SOCKET_FILE_PATH)
}
