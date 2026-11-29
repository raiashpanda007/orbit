package worker_mdns

import (
	"context"
	"log/slog"

	"github.com/grandcat/zeroconf"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

func RegisterNode(rootCtx context.Context, sysError *system_error.SystemError, log *slog.Logger, store *types.STORE, discoverdNodes <-chan bool) {
	info := store.GetInfo()

	server, err := zeroconf.Register(
		info.NAME,
		"_orbit._tcp",
		"local.",
		info.NETWORK_PORT,
		[]string{
			"", //TODO: MAKE SURE TO ADD DETAILS ABOUT WORKERS
		},
		nil,
	)

	if err != nil {
		sysError.NewError(rootCtx, "UNABLE TO REGISTER WORKER ON THE mDNS", 3, err)
		return
	}
	log.Info("REGISTERED DEVICE ON MDNS")

	select {
	case <-rootCtx.Done():
		server.Shutdown()
		return

	case <-discoverdNodes:
		// TODO: Save in the store too that
		log.Info("MASTER FOUND, STOPPING mDNS REGISTRATION")
		server.Shutdown()
		return
	}
}
