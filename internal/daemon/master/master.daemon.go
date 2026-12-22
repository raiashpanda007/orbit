package master_daemon

import (
	"errors"

	cli_service "github.com/raiashpanda007/orbit/internal/cli/service"
	"github.com/raiashpanda007/orbit/internal/daemon"
	master_mdns "github.com/raiashpanda007/orbit/internal/daemon/master/mdns"
	master_worker_com "github.com/raiashpanda007/orbit/internal/daemon/master/workers"
	"github.com/raiashpanda007/orbit/internal/store"
	"github.com/raiashpanda007/orbit/internal/types"
	"github.com/raiashpanda007/orbit/internal/utils"
)

// TODO: We have to add mechanism to ping workers continuously

func Start(daemonState *daemon.Daemon) {
	inputMsgChan := make(chan types.PingChannelType, 10)
	outMsgChan := make(chan types.OutputPingChannel, 10)

	// Started before InitStore: restart reconcile and early HTTP calls push to the ping channel.
	go utils.ProcessPingMessages(daemonState, inputMsgChan, "worker/ping", outMsgChan)

	masterStore, isRestart := store.InitStore(daemonState, nil, inputMsgChan)
	if masterStore == nil {
		daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO START MASTER", 3, errors.New("Can't create store"))
		return
	}

	go utils.ProcessOutputMsgChan(daemonState, outMsgChan)
	go cli_service.StartCliService(daemonState)
	// Restart: saved workers were reconciled, so no discovery.
	if isRestart {
		daemonState.Log.Info("RESTART, SKIPPING DISCOVERY")
		return
	}
	workerManager := master_worker_com.InitWorkerManager(daemonState)
	go master_mdns.Discover(daemonState.RootCtx, daemonState, workerManager)

}
