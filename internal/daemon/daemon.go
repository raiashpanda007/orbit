package daemon

import (
	"context"
	"log/slog"

	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

type Daemon struct {
	Role          string
	RootCtx       context.Context
	RootCtxCancel context.CancelCauseFunc
	Store         *types.STORE
	Log           *slog.Logger
	SysErr        *system_error.SystemError
}
