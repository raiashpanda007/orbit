package master_mdns

import (
	"context"
	"log/slog"
	"time"

	"github.com/grandcat/zeroconf"
	master_worker_com "github.com/raiashpanda007/orbit/internal/daemon/master/workers"
	system_error "github.com/raiashpanda007/orbit/internal/error"
)

func Discover(rootCtx context.Context, log *slog.Logger, sysError *system_error.SystemError, workerManager master_worker_com.WorkerManager) {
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

				// TODO: Update central node registry
				// TODO: dedupe repeat mDNS announcements of the same worker (AddNodes appends duplicates)
				if len(entry.AddrIPv4) == 0 {
					log.Warn("DISCOVERED NODE HAS NO IPV4, SKIPPING", "name", entry.Instance)
					continue
				}

				log.Info("DISCOVERED NODE", "name", entry.Instance, "ipv4", entry.AddrIPv4, "port", entry.Port)

				// Goroutine so a slow worker doesn't block zeroconf's unbuffered channel.
				go workerManager.AddNode(entry.AddrIPv4[0].String(), entry.Port)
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

	<-discoveryCtx.Done()

	log.Info("DISCOVERY ENDED")
}
