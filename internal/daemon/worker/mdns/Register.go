package worker_mdns

import (
	"context"
	"time"

	"github.com/grandcat/zeroconf"
	"github.com/raiashpanda007/orbit/internal/daemon"
	"github.com/raiashpanda007/orbit/internal/types"
)

const registerTimeout = 60 * time.Second

func RegisterNode(daemonState *daemon.Daemon, discoverdNodes <-chan bool) {
	// Restart: RetryWithMaster already reached the saved master; don't advertise.
	if payload, err := daemonState.Store.WorkerPayload(); err == nil {
		if payload.MasterInfo.ID != "" && payload.MasterInfo.STATUS == types.ONLINE {
			daemonState.Log.Info("MASTER ALREADY RECONCILED, SKIPPING mDNS")
			return
		}
	}

	info := daemonState.Store.GetInfo()

	server, err := zeroconf.Register(
		info.NAME,
		"_orbit._tcp",
		"local.",
		info.NETWORK_PORT,
		[]string{
			"",
		},
		nil,
	)

	if err != nil {
		daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO REGISTER WORKER ON THE mDNS", 3, err)
		return
	}
	defer server.Shutdown()
	daemonState.Log.Info("REGISTERED DEVICE ON MDNS")

	timeoutCtx, cancel := context.WithTimeout(daemonState.RootCtx, registerTimeout)
	defer cancel()

	select {
	case <-discoverdNodes:
		daemonState.Log.Info("MASTER FOUND, STOPPING mDNS REGISTRATION")

	case <-timeoutCtx.Done():
		if daemonState.RootCtx.Err() != nil {
			daemonState.Log.Info("WORKER STOPPED, STOPPING mDNS")
			return
		}
		daemonState.Log.Info("REGISTER TIMEOUT, STOPPING mDNS")
	}
}
