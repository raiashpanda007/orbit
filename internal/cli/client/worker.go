package client

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/raiashpanda007/orbit/internal/types"
)

// ErrMasterNotUpdated: the worker saved the edit, but couldn't send it to its master.
var ErrMasterNotUpdated = errors.New("saved on this worker, but its master wasn't updated")

// ErrMasterNotTold: the worker wiped itself and stopped, but couldn't tell its master.
var ErrMasterNotTold = errors.New("worker deleted, but its master wasn't told")

// Worker calls the worker daemon on this machine, over ~/.orbit/worker.sock.
type Worker struct {
	c *Client
}

func NewWorker(log *slog.Logger) *Worker {
	return &Worker{c: newClient(log, "worker", workerSocketPath)}
}

// Info returns this worker's node and the master it is paired with.
func (w *Worker) Info(ctx context.Context) (types.NODE_STORE_PAYLOAD, error) {
	var payload types.NODE_STORE_PAYLOAD
	err := w.c.do(ctx, request{method: http.MethodGet, path: "/node", timeout: requestTimeout}, &payload)
	return payload, err
}

// Update edits this worker's node, then its master's copy. On ErrMasterNotUpdated the node is still returned.
func (w *Worker) Update(ctx context.Context, update NodeUpdate) (types.NODE, error) {
	var node types.NODE
	err := w.c.do(ctx, request{method: http.MethodPut, path: "/node", body: update, timeout: requestTimeout}, &node)
	if isPartial(err) {
		return node, ErrMasterNotUpdated
	}
	return node, err
}

// Kill stops the worker and everything it runs. Its data stays.
func (w *Worker) Kill(ctx context.Context) error {
	return w.c.do(ctx, request{method: http.MethodPost, path: "/node/kill", timeout: requestTimeout}, nil)
}

// Shutdown stops the worker. Its data stays, so it rejoins its master when started again.
func (w *Worker) Shutdown(ctx context.Context) error {
	return w.c.do(ctx, request{method: http.MethodPost, path: "/node/shutdown", timeout: requestTimeout}, nil)
}

// Delete removes the worker from its master, wipes ~/.orbit and stops the worker.
func (w *Worker) Delete(ctx context.Context) error {
	err := w.c.do(ctx, request{method: http.MethodDelete, path: "/node", timeout: requestTimeout}, nil)
	if isPartial(err) {
		return ErrMasterNotTold
	}
	return err
}

// isPartial: the daemon did its own part (206) but couldn't reach the other side.
func isPartial(err error) bool {
	apiErr, ok := errors.AsType[*APIError](err)
	return ok && apiErr.Status == http.StatusPartialContent
}
