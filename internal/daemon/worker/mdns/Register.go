package worker_mdns

import (
	"context"
	"log/slog"

	"github.com/grandcat/zeroconf"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

func RegisterNode(rootCtx context.Context, sysError *system_error.SystemError, log *slog.Logger, store *types.STORE, discoverdNodes chan bool) {

	server, err := zeroconf.Register(
		store.GetInfo().NAME,
		"_orbit._tcp",
		"local.",
		store.GetInfo().NETWORK_PORT,
		[]string{
			"", //TODO: MAKE SURE TO ADD DETAILS ABOUT WORKERS
		},
		nil,
	)

	if err != nil {
		sysError.NewError(rootCtx, "UNABLE TO REGISTER WORKER ON THE mDNS", 3, err)
		return
	}

	select {
	case <-rootCtx.Done():
		server.Shutdown()
		return

	case <-discoverdNodes:
		// TODO: Save in the store too that
		server.Shutdown()
		return
	}
}
