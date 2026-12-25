// Package client calls the orbitd daemon on this machine over its Unix socket.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/raiashpanda007/orbit/internal/types"
)

// The socket paths must match MASTER_CLI_SOCKET_FILE_PATH and WORKER_CLI_SOCKET_FILE_PATH in internal/daemon.
const (
	masterSocketPath = ".orbit/master.sock"
	workerSocketPath = ".orbit/worker.sock"
)

const (
	requestTimeout  = 10 * time.Second // above the master's own 5 s wait for a worker
	discoverTimeout = 30 * time.Second // the master browses for about 12 s before it answers
)

// ErrNotRunning: nothing is listening on the master's socket.
var ErrNotRunning = errors.New("the master daemon isn't running on this machine")

// ErrWorkerNotRunning: nothing is listening on the worker's socket.
var ErrWorkerNotRunning = errors.New("the worker daemon isn't running on this machine")

// APIError is an error reply from the daemon.
type APIError struct {
	Status  int
	Message string
	Detail  string
}

func (e *APIError) Error() string {
	switch {
	case e.Detail == "":
		return e.Message
	case strings.HasPrefix(e.Detail, e.Message):
		return e.Detail // the detail already starts with the message
	default:
		return e.Message + ": " + e.Detail
	}
}

// Client calls the master daemon. It only connects when a request is made.
type Client struct {
	http *http.Client
	log  *slog.Logger
	role string // the daemon it calls: "master" or "worker"
}

func New(log *slog.Logger) *Client {
	return newClient(log, "master", masterSocketPath)
}

func newClient(log *slog.Logger, role, socketPath string) *Client {
	return &Client{
		http: &http.Client{Transport: &http.Transport{DialContext: dialSocket(socketPath)}},
		log:  log,
		role: role,
	}
}

// dialSocket connects to ~/socketPath, whatever host the request names.
func dialSocket(socketPath string) func(ctx context.Context, _, _ string) (net.Conn, error) {
	return func(ctx context.Context, _, _ string) (net.Conn, error) {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("find home directory: %w", err)
		}
		var dialer net.Dialer
		return dialer.DialContext(ctx, "unix", filepath.Join(home, socketPath))
	}
}

type request struct {
	method  string
	path    string
	body    any // nil for no body
	timeout time.Duration
}

// do sends r and decodes the reply's data into out: a pointer, or nil if there is no data to read.
func (c *Client) do(ctx context.Context, r request, out any) error {
	var body io.Reader
	if r.body != nil {
		raw, err := json.Marshal(r.body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		body = bytes.NewReader(raw)
	}

	reqCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	// The host is a placeholder: dialSocket always connects to the socket.
	req, err := http.NewRequestWithContext(reqCtx, r.method, "http://orbit"+r.path, body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	start := time.Now()
	res, err := c.http.Do(req)
	if err != nil {
		return c.requestError(ctx, r, err)
	}
	defer res.Body.Close()
	c.log.Debug("daemon replied", "method", r.method, "path", r.path, "status", res.StatusCode, "took", time.Since(start))

	// Decoding into RESPONSE.Data fills out, because Data already holds its pointer.
	reply := types.RESPONSE{Data: out}
	if err := json.NewDecoder(res.Body).Decode(&reply); err != nil {
		if reqCtx.Err() != nil {
			return c.requestError(ctx, r, reqCtx.Err())
		}
		return fmt.Errorf("unexpected reply from the %s daemon (HTTP %d): %w", c.role, res.StatusCode, err)
	}
	// 206 means only part of the work was done, even though the reply says success.
	if !reply.Success || res.StatusCode == http.StatusPartialContent {
		return &APIError{Status: res.StatusCode, Message: reply.Message, Detail: reply.Error}
	}
	return nil
}

// requestError turns a failed request into a message without the internal URL.
func (c *Client) requestError(ctx context.Context, r request, err error) error {
	switch {
	case errors.Is(err, syscall.ENOENT), errors.Is(err, syscall.ECONNREFUSED):
		if c.role == "worker" {
			return ErrWorkerNotRunning
		}
		return ErrNotRunning
	case ctx.Err() != nil:
		return errors.New("cancelled")
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("the %s daemon didn't answer within %s", c.role, r.timeout)
	}
	if urlErr, ok := errors.AsType[*url.Error](err); ok {
		err = urlErr.Err
	}
	return fmt.Errorf("call the %s daemon: %w", c.role, err)
}
