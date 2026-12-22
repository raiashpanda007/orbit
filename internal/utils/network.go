package utils

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/raiashpanda007/orbit/internal/daemon"
	system_error "github.com/raiashpanda007/orbit/internal/error"
)

const serverShutdownTimeout = 5 * time.Second

// ErrPortInUse: the asked port is already taken; the caller decides what to do.
var ErrPortInUse = errors.New("port already in use")

func StartRandomPortServer(daemonState *daemon.Daemon, wg *sync.WaitGroup, router chi.Router) (port int) {
	port, err := StartServerOnPort(daemonState, wg, router, 0)
	if err != nil {
		daemonState.SysErr.NewError(daemonState.RootCtx, "listen on random port", system_error.ErrFatal, err)
		return 0
	}
	return port
}

// StartServerOnPort serves router on the given port; port 0 picks a random free port.
// Returns ErrPortInUse if the port is taken, any other listen error as is.
func StartServerOnPort(daemonState *daemon.Daemon, wg *sync.WaitGroup, router chi.Router, port int) (int, error) {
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
		BaseContext:       func(net.Listener) context.Context { return daemonState.RootCtx },
	}

	wg.Go(func() {
		err := server.Serve(listener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			daemonState.SysErr.NewError(daemonState.RootCtx, "http server stopped unexpectedly", system_error.ErrFatal, err)
		}
	})

	wg.Go(func() {
		<-daemonState.RootCtx.Done()

		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(daemonState.RootCtx), serverShutdownTimeout)
		defer cancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			daemonState.Log.Warn("http server did not shut down in time, closing", "port", port, "err", err)
			_ = server.Close()
		}
		daemonState.Log.Info("http server stopped", "port", port)
	})

	daemonState.Log.Info("http server listening", "port", port)
	return port, nil
}

func StartServerOnSockFile(daemonState *daemon.Daemon, router chi.Router, sockFilePath string) {

	home, err := os.UserHomeDir()
	if err != nil {
		daemonState.SysErr.NewError(daemonState.RootCtx, "CAN'T READ HOME DIR", 3, err)
		return
	}
	sockFilePath = filepath.Join(home, sockFilePath)
	err = os.Remove(sockFilePath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO DELETE OLD SOCKET FILE", 3, err)
		return
	}

	// TODO: Add permission support for unix socket file path

	listener, err := net.Listen("unix", sockFilePath)

	if err != nil {
		daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO START SOCKET SERVER", 3, err)
		return
	}

	defer os.Remove(sockFilePath)

	server := http.Server{
		Handler: router,
	}

	go func() {
		daemonState.Log.Info("STARTING SOCK SERVER", "socket file path :", sockFilePath)
		err := server.Serve(listener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			daemonState.SysErr.NewError(daemonState.RootCtx, "unable to serve socket file server", 3, err)
			return
		}

	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(quit)

	select {
	case <-daemonState.RootCtx.Done():
	case <-quit:
	}
	childCtx, cancel := context.WithTimeout(context.Background(), serverShutdownTimeout)
	defer cancel()
	daemonState.Log.Info("CLOSING SERVER AT ", "SOCKFILEPATH", sockFilePath)
	err = server.Shutdown(childCtx)
	if err != nil {
		daemonState.Log.Error("SERVER SHUTDOWN FAILED", "error", err)
		if closeErr := server.Close(); closeErr != nil {
			daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO CLOSE SOCKET SERVER", 3, closeErr)
		}
	}
}
