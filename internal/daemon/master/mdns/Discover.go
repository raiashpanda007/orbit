package master_mdns

import (
	"context"
	"time"

	"github.com/grandcat/zeroconf"
	"github.com/raiashpanda007/orbit/internal/daemon"
	master_worker_com "github.com/raiashpanda007/orbit/internal/daemon/master/workers"
)

// ctx bounds this one discovery: the root ctx at startup, the request ctx from the CLI.
func Discover(ctx context.Context, daemonState *daemon.Daemon, workerManager master_worker_com.WorkerManager) {
	resolver, err := zeroconf.NewResolver(nil)
	if err != nil {
		daemonState.SysErr.NewError(ctx, "Unable TO start resolver for mdns ", 3, err)
		return
	}

	discoveryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	entries := make(chan *zeroconf.ServiceEntry)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return

			case entry, ok := <-entries:
				// zeroconf closes entries when the browse ends.
				if !ok {
					return
				}
				if entry == nil {
					continue
				}

				if len(entry.AddrIPv4) == 0 {
					daemonState.Log.Warn("DISCOVERED NODE HAS NO IPV4, SKIPPING", "name", entry.Instance)
					continue
				}

				daemonState.Log.Info("DISCOVERED NODE", "name", entry.Instance, "ipv4", entry.AddrIPv4, "port", entry.Port)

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
		daemonState.SysErr.NewError(ctx, "Unable to browse browse devices", 3, err)
		return
	}

	<-discoveryCtx.Done()

	daemonState.Log.Info("DISCOVERY ENDED")
}
