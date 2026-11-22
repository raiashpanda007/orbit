package master_daemon

import (
	"context"
	"log/slog"

	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/store"
)

func Start(rootCtx context.Context, sysError *system_error.SystemError, log *slog.Logger) {
	store.InitStore(rootCtx, "master", log, sysError)
}
