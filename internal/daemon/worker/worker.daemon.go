package worker_daemon

import (
	"context"
	"errors"
	"log/slog"

	cli_service "github.com/raiashpanda007/orbit/internal/cli/service"
	worker_mdns "github.com/raiashpanda007/orbit/internal/daemon/worker/mdns"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/store"
	"github.com/raiashpanda007/orbit/internal/types"
	"github.com/raiashpanda007/orbit/internal/utils"
)

func Start(rootCtx context.Context, sysError *system_error.SystemError, log *slog.Logger) {
	discoverChan := make(chan bool, 1)
	inputMsgChan := make(chan types.PingChannelType, 10)
	outMsgChan := make(chan types.OutputPingChannel, 10)

	// Started before InitStore: the restart reconcile pushes the saved master to the ping channel.
	go utils.ProcessPingMessages("worker", rootCtx, log, sysError, inputMsgChan, "master/ping", outMsgChan)

	workerStore, _ := store.InitStore(rootCtx, "worker", log, sysError, discoverChan, inputMsgChan)
	if workerStore == nil {
		sysError.NewError(rootCtx, "UNABLE TO START WORKER", 3, errors.New("Can't create store"))
		return
	}

	// Advertise until a master POSTs /master, or 60s. Skipped if RetryWithMaster already succeeded.
	go worker_mdns.RegisterNode(rootCtx, sysError, log, workerStore, discoverChan)
	go utils.ProcessOutputMsgChan("worker", rootCtx, log, sysError, outMsgChan, workerStore)

	go cli_service.StartCliService(rootCtx, log, sysError, "worker", workerStore)
}
