package worker_daemon

import (
	"context"
	"log/slog"

	worker_mdns "github.com/raiashpanda007/orbit/internal/daemon/worker/mdns"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/store"
	"github.com/raiashpanda007/orbit/internal/types"
)

func Start(rootCtx context.Context, sysError *system_error.SystemError, log *slog.Logger) {
	// POST /master handler sends on this to stop mDNS; buffered so it never blocks.
	discoverChan := make(chan bool, 1)
	inputMsgChan := make(chan types.PingChannelType, 10)

	workerStore := store.InitStore(rootCtx, "worker", log, sysError, discoverChan, inputMsgChan)
	if workerStore == nil {
		return
	}

	// Server is up and store saved, so safe to advertise now.
	go worker_mdns.RegisterNode(rootCtx, sysError, log, workerStore, discoverChan)
}
