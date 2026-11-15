package system_error

import (
	"context"
	"log/slog"
	"runtime"
	"strings"
	"time"
)

const (
	ErrInvalidData = 1 // bad input/data; warn and continue
	ErrNoResponse  = 2 // a peer/request did not answer; warn and continue
	ErrFatal       = 3 // the daemon cannot continue
)

type SystemError struct {
	errBuff chan DaemonError
	log     *slog.Logger
}

type DaemonError struct {
	Message   string
	Trace     string
	ErrorCode int
	Err       error
}

func (e DaemonError) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e DaemonError) Unwrap() error { return e.Err }

func InitSystemError(log *slog.Logger) *SystemError {
	return &SystemError{
		errBuff: make(chan DaemonError),
		log:     log,
	}
}

func (r *SystemError) NewError(ctx context.Context, message string, errorCode int, err error) {
	// The caller of NewError: used for the trace and for the log's source.
	var pcs [1]uintptr
	runtime.Callers(2, pcs[:]) // skip runtime.Callers and NewError
	caller := pcs[0]

	daemonErr := DaemonError{
		Message:   message,
		Trace:     funcName(caller),
		ErrorCode: errorCode,
		Err:       err,
	}

	r.logError(ctx, daemonErr, caller)

	select {
	case r.errBuff <- daemonErr:
	case <-ctx.Done():
	}
}

func funcName(pc uintptr) string {
	frame, _ := runtime.CallersFrames([]uintptr{pc}).Next()
	name := frame.Function
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	return name
}

func (r *SystemError) logError(ctx context.Context, e DaemonError, caller uintptr) {
	level := slog.LevelWarn
	if e.ErrorCode != ErrInvalidData && e.ErrorCode != ErrNoResponse {
		level = slog.LevelError // ErrFatal, or an unknown code
	}

	if !r.log.Enabled(ctx, level) {
		return
	}

	rec := slog.NewRecord(time.Now(), level, e.Message, caller)
	rec.AddAttrs(slog.Int("code", e.ErrorCode))
	if e.Trace != "" {
		rec.AddAttrs(slog.String("trace", e.Trace))
	}
	if e.Err != nil {
		rec.AddAttrs(slog.Any("err", e.Err))
	}
	_ = r.log.Handler().Handle(ctx, rec)
}

func (r *SystemError) HandleError(ctx context.Context, shutdown context.CancelCauseFunc) {
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-r.errBuff:
			switch e.ErrorCode {
			case ErrInvalidData, ErrNoResponse:
				continue
			case ErrFatal:
				r.log.Error("fatal error, shutting down daemon", "error", e.Message, "trace", e.Trace)
				shutdown(e)
				return
			default:
				r.log.Warn("error with unknown code, continuing", "code", e.ErrorCode, "error", e.Message)
			}
		}
	}
}
