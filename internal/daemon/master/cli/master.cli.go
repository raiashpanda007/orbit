package master_cli

import (
	"context"
	"log/slog"

	master_routes "github.com/raiashpanda007/orbit/internal/daemon/master/routes"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
	"github.com/raiashpanda007/orbit/internal/utils"
)

const MASTER_CLI_SOCKET_FILE_PATH string = ".orbit/master.sock"

func InitMasterCLIService(rootCtx context.Context, sysErr *system_error.SystemError, log *slog.Logger, store *types.STORE) {
	masterCliRouter := master_routes.MasterCliWorkerRouter(store, sysErr, log)

	go utils.StartServerOnSockFile(rootCtx, sysErr, log, masterCliRouter, MASTER_CLI_SOCKET_FILE_PATH)

}
