package utils

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	system_error "github.com/raiashpanda007/orbit/internal/error"
)

const serverShutdownTimeout = 5 * time.Second

func StartRandomPortServer(ctx context.Context, wg *sync.WaitGroup, sysError *system_error.SystemError, log *slog.Logger, router chi.Router) (port int) {
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		sysError.NewError(ctx, "listen on random port", system_error.ErrFatal, err)
		return 0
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
	return port
}
