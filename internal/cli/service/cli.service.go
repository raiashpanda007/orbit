package cli_service

import (
	"context"
	"log/slog"

	master_cli "github.com/raiashpanda007/orbit/internal/daemon/master/cli"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

func StartCliService(rootCtx context.Context, log *slog.Logger, sysErr *system_error.SystemError, role string, store *types.STORE) {
	if role == "master" {
		master_cli.InitMasterCLIService(rootCtx, sysErr, log, store)
	} else if role == "worker" {
		log.Info("WORKER CLI SERVICE WAS CALLED ")
	}
}
