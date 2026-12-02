package utils

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	system_error "github.com/raiashpanda007/orbit/internal/error"
)

const serverShutdownTimeout = 5 * time.Second

// ErrPortInUse: the asked port is already taken; the caller decides what to do.
var ErrPortInUse = errors.New("port already in use")

func StartRandomPortServer(ctx context.Context, wg *sync.WaitGroup, sysError *system_error.SystemError, log *slog.Logger, router chi.Router) (port int) {
	port, err := StartServerOnPort(ctx, wg, sysError, log, router, 0)
	if err != nil {
		sysError.NewError(ctx, "listen on random port", system_error.ErrFatal, err)
		return 0
	}
	return port
}

// StartServerOnPort serves router on the given port; port 0 picks a random free port.
// Returns ErrPortInUse if the port is taken, any other listen error as is.
func StartServerOnPort(ctx context.Context, wg *sync.WaitGroup, sysError *system_error.SystemError, log *slog.Logger, router chi.Router, port int) (int, error) {
	listener, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if err != nil {
		if errors.Is(err, syscall.EADDRINUSE) {
			return 0, ErrPortInUse
		}
		return 0, err
	}
	port = listener.Addr().(*net.TCPAddr).Port

	server := &http.Server{
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	wg.Go(func() {
		err := server.Serve(listener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			sysError.NewError(ctx, "http server stopped unexpectedly", system_error.ErrFatal, err)
		}
	})

	wg.Go(func() {
		<-ctx.Done()

		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), serverShutdownTimeout)
		defer cancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Warn("http server did not shut down in time, closing", "port", port, "err", err)
			_ = server.Close()
		}
		log.Info("http server stopped", "port", port)
	})

	log.Info("http server listening", "port", port)
	return port, nil
}
