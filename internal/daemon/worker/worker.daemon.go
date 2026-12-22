package worker_daemon

import (
	"errors"

	cli_service "github.com/raiashpanda007/orbit/internal/cli/service"
	"github.com/raiashpanda007/orbit/internal/daemon"
	worker_mdns "github.com/raiashpanda007/orbit/internal/daemon/worker/mdns"
	"github.com/raiashpanda007/orbit/internal/store"
	"github.com/raiashpanda007/orbit/internal/types"
	"github.com/raiashpanda007/orbit/internal/utils"
)

func Start(daemonState *daemon.Daemon) {
	discoverChan := make(chan bool, 1)
	inputMsgChan := make(chan types.PingChannelType, 10)
	outMsgChan := make(chan types.OutputPingChannel, 10)

	// Started before InitStore: the restart reconcile pushes the saved master to the ping channel.
	go utils.ProcessPingMessages(daemonState, inputMsgChan, "master/ping", outMsgChan)

	workerStore, _ := store.InitStore(daemonState, discoverChan, inputMsgChan)
	if workerStore == nil {
		daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO START WORKER", 3, errors.New("Can't create store"))
		return
	}

	// Advertise until a master POSTs /master, or 60s. Skipped if RetryWithMaster already succeeded.
	go worker_mdns.RegisterNode(daemonState, discoverChan)
	go utils.ProcessOutputMsgChan(daemonState, outMsgChan)

	go cli_service.StartCliService(daemonState)
}
