package worker_daemon

import (
	"context"
	"errors"
	"log/slog"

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

	// TODO: on restart, advertising never stops (only POST /master or /node stops it) and a new master can take this worker over.
	// Fix: stop advertising once RetryWithMaster succeeds; keep it only if the master can't be reached.
	// Server is up and store saved, so safe to advertise now.
	go worker_mdns.RegisterNode(rootCtx, sysError, log, workerStore, discoverChan)
	go utils.ProcessOutputMsgChan("worker", rootCtx, log, sysError, outMsgChan, workerStore)
}
