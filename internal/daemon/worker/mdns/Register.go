package worker_mdns

import (
	"context"
	"log/slog"
	"time"

	"github.com/grandcat/zeroconf"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

const registerTimeout = 60 * time.Second

func RegisterNode(rootCtx context.Context, sysError *system_error.SystemError, log *slog.Logger, store *types.STORE, discoverdNodes <-chan bool) {
	// Restart: RetryWithMaster already reached the saved master; don't advertise.
	if decoded, err := store.DecodePayload(); err == nil {
		if payload, ok := decoded.(*types.NODE_STORE_PAYLOAD); ok {
			if payload.MasterInfo.ID != "" && payload.MasterInfo.STATUS == types.ONLINE {
				log.Info("MASTER ALREADY RECONCILED, SKIPPING mDNS")
				return
			}
		}
	}

	info := store.GetInfo()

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
		sysError.NewError(rootCtx, "UNABLE TO REGISTER WORKER ON THE mDNS", 3, err)
		return
	}
	defer server.Shutdown()
	log.Info("REGISTERED DEVICE ON MDNS")

	timeoutCtx, cancel := context.WithTimeout(rootCtx, registerTimeout)
	defer cancel()

	select {
	case <-discoverdNodes:
		log.Info("MASTER FOUND, STOPPING mDNS REGISTRATION")

	case <-timeoutCtx.Done():
		if rootCtx.Err() != nil {
			log.Info("WORKER STOPPED, STOPPING mDNS")
			return
		}
		log.Info("REGISTER TIMEOUT, STOPPING mDNS")
	}
}
