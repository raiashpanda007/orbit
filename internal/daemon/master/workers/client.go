package master_worker_com

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

const workerRequestTimeout = 5 * time.Second

type WorkerManager interface {
	AddNode(ip string, port int)
}

type workerManager struct {
	store    *types.STORE
	log      *slog.Logger
	sysError *system_error.SystemError
	ctx      context.Context
	client   *http.Client
}

// workerResponse is the worker's reply, with Data typed as NODE.
type workerResponse struct {
	Success bool       `json:"success"`
	Message string     `json:"message,omitempty"`
	Data    types.NODE `json:"data"`
	Error   string     `json:"error,omitempty"`
}

func InitWorkerManager(rootCtx context.Context, store *types.STORE, log *slog.Logger, sysError *system_error.SystemError) WorkerManager {
	return &workerManager{
		store:    store,
		log:      log,
		sysError: sysError,
		ctx:      rootCtx,
		client:   &http.Client{Timeout: workerRequestTimeout},
	}
}

// AddNode sends the master's info to a worker and saves the NODE it replies with.
func (r *workerManager) AddNode(ip string, port int) {
	info := r.store.GetInfo()

	// Don't want to send info of other nodes to one node as of rn.
	masterInfo := types.MASTER_NODE_INFO{
		ID:           info.ID,
		NAME:         info.NAME,
		IP:           info.IP,
		NETWORK_PORT: info.NETWORK_PORT,
	}

	jsonData, err := json.Marshal(masterInfo)
	if err != nil {
		r.sysError.NewError(r.ctx, "UNABLE TO ENCODE MASTER INFO FOR WORKER", system_error.ErrInvalidData, err)
		return
	}

	workerInfoEndpoint := "http://" + net.JoinHostPort(ip, strconv.Itoa(port)) + "/master"

	req, err := http.NewRequestWithContext(r.ctx, http.MethodPost, workerInfoEndpoint, bytes.NewReader(jsonData))
	if err != nil {
		r.sysError.NewError(r.ctx, "UNABLE TO BUILD WORKER REQUEST", system_error.ErrInvalidData, err)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	r.log.Info("SENDING WORKER REQUEST FOR CONNECTION", "url", workerInfoEndpoint)

	res, err := r.client.Do(req)
	if err != nil {
		r.sysError.NewError(r.ctx, "WORKER DID NOT ANSWER", system_error.ErrNoResponse, err)
		return
	}
	defer res.Body.Close()

	var body workerResponse
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		r.sysError.NewError(r.ctx, "INVALID RESPONSE FROM WORKER", system_error.ErrInvalidData, err)
		return
	}

	if res.StatusCode != http.StatusCreated || !body.Success {
		r.sysError.NewError(r.ctx, "WORKER REJECTED MASTER INFO", system_error.ErrNoResponse,
			fmt.Errorf("status %d: %s %s", res.StatusCode, body.Message, body.Error))
		return
	}

	node := body.Data
	// Worker reports 127.0.0.1; use the address we reached it on.
	node.IP = ip
	node.PORT = port
	// The worker just replied 201, so it is up.
	node.Status = types.ONLINE

	// Known ID: update the saved node. Unknown ID: add it below.
	err = r.store.UpdateNode(node)
	if err == nil {
		r.log.Info("WORKER UPDATED", "id", node.ID, "name", node.NAME, "ip", node.IP, "port", node.PORT)
		return
	}
	if !errors.Is(err, types.ErrNodeNotFound) {
		r.sysError.NewError(r.ctx, "UNABLE TO UPDATE WORKER", system_error.ErrInvalidData, err)
		return
	}

	if err := r.store.AddNodes(node); err != nil {
		r.sysError.NewError(r.ctx, "UNABLE TO SAVE WORKER", system_error.ErrInvalidData, err)
		return
	}

	r.log.Info("WORKER SAVED", "id", node.ID, "name", node.NAME, "ip", node.IP, "port", node.PORT)
}
