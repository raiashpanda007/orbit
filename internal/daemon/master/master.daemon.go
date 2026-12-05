package master_daemon

import (
	"context"
	"log/slog"

	master_mdns "github.com/raiashpanda007/orbit/internal/daemon/master/mdns"
	master_worker_com "github.com/raiashpanda007/orbit/internal/daemon/master/workers"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/store"
	"github.com/raiashpanda007/orbit/internal/types"
)

// TODO: We have to add mechanism to ping workers continuously

func Start(rootCtx context.Context, sysError *system_error.SystemError, log *slog.Logger) {
	inputMsgChan := make(chan types.PingChannelType, 10)
	masterStore := store.InitStore(rootCtx, "master", log, sysError, nil, inputMsgChan)
	if masterStore == nil {
		return
	}
	workerManager := master_worker_com.InitWorkerManager(rootCtx, masterStore, log, sysError)
	go master_mdns.Discover(rootCtx, log, sysError, workerManager)
}
