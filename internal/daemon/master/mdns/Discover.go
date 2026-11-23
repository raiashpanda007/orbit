package master_mdns

import (
	"context"
	"log/slog"
	"time"

	"github.com/grandcat/zeroconf"
	system_error "github.com/raiashpanda007/orbit/internal/error"
)

func Discover(rootCtx context.Context, log *slog.Logger, sysError *system_error.SystemError) {
	resolver, err := zeroconf.NewResolver(nil)
	if err != nil {
		sysError.NewError(rootCtx, "Unable TO start resolver for mdns ", 3, err)
		return
	}

	discoveryCtx, cancel := context.WithTimeout(rootCtx, 10*time.Second)
	defer cancel()
	entries := make(chan *zeroconf.ServiceEntry)
	go func() {
		for {
			select {
			case <-rootCtx.Done():
				return

			case entry := <-entries:
				if entry == nil {
					continue
				}

				// Update central node registry
				log.Info(entry.Instance, entry.AddrIPv4)
			}
		}
	}()
	err = resolver.Browse(
		discoveryCtx,
		"_orbit._tcp",
		"local.",
		entries,
	)

	if err != nil {
		sysError.NewError(rootCtx, "Unable to browse browse devices", 3, err)
		return
	}
}
