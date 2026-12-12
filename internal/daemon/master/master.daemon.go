package master_daemon

import (
	"context"
	"errors"
	"log/slog"

	master_mdns "github.com/raiashpanda007/orbit/internal/daemon/master/mdns"
	master_worker_com "github.com/raiashpanda007/orbit/internal/daemon/master/workers"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/store"
	"github.com/raiashpanda007/orbit/internal/types"
	"github.com/raiashpanda007/orbit/internal/utils"
)

// TODO: We have to add mechanism to ping workers continuously

func Start(rootCtx context.Context, sysError *system_error.SystemError, log *slog.Logger) {
	inputMsgChan := make(chan types.PingChannelType, 10)
	outMsgChan := make(chan types.OutputPingChannel, 10)
	writeChan := make(chan types.DiskWrite, 10)

	// Started before InitStore: restart reconcile and early HTTP calls push to the ping channel.
	go utils.ProcessPingMessages("master", rootCtx, log, sysError, inputMsgChan, "worker/ping", outMsgChan)
	go store.ProcessDiskWrites(rootCtx, log, sysError, writeChan)

	masterStore, isRestart := store.InitStore(rootCtx, "master", log, sysError, nil, inputMsgChan, writeChan)
	if masterStore == nil {
		sysError.NewError(rootCtx, "UNABLE TO START MASTER", 3, errors.New("Can't create store"))
		return
	}

	go utils.ProcessOutputMsgChan("master", rootCtx, log, sysError, outMsgChan, masterStore)
	// Restart: saved workers were reconciled, so no discovery.
	if isRestart {
		log.Info("RESTART, SKIPPING DISCOVERY")
		return
	}
	workerManager := master_worker_com.InitWorkerManager(rootCtx, masterStore, log, sysError)
	go master_mdns.Discover(rootCtx, log, sysError, workerManager)

}
