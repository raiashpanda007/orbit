package master_worker_com

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/raiashpanda007/orbit/internal/daemon"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

const workerRequestTimeout = 5 * time.Second

type WorkerManager interface {
	AddNode(ip string, port int)
}

type workerManager struct {
	*daemon.Daemon
	client *http.Client
}

// workerResponse is the worker's reply, with Data typed as NODE.
type workerResponse struct {
	Success bool       `json:"success"`
	Message string     `json:"message,omitempty"`
	Data    types.NODE `json:"data"`
	Error   string     `json:"error,omitempty"`
}

func InitWorkerManager(daemonState *daemon.Daemon) WorkerManager {
	return &workerManager{
		Daemon: daemonState,
		client: &http.Client{Timeout: workerRequestTimeout},
	}
}

// AddNode sends the master's info to a worker and saves the NODE it replies with.
func (r *workerManager) AddNode(ip string, port int) {
	info := r.Store.GetInfo()

	// Don't want to send info of other nodes to one node as of rn.
	masterInfo := types.MASTER_NODE_INFO{
		ID:           info.ID,
		NAME:         info.NAME,
		IP:           info.IP,
		NETWORK_PORT: info.NETWORK_PORT,
	}

	jsonData, err := json.Marshal(masterInfo)
	if err != nil {
		r.SysErr.NewError(r.RootCtx, "UNABLE TO ENCODE MASTER INFO FOR WORKER", system_error.ErrInvalidData, err)
		return
	}

	workerInfoEndpoint := "http://" + net.JoinHostPort(ip, strconv.Itoa(port)) + "/master"

	req, err := http.NewRequestWithContext(r.RootCtx, http.MethodPost, workerInfoEndpoint, bytes.NewReader(jsonData))
	if err != nil {
		r.SysErr.NewError(r.RootCtx, "UNABLE TO BUILD WORKER REQUEST", system_error.ErrInvalidData, err)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	r.Log.Info("SENDING WORKER REQUEST FOR CONNECTION", "url", workerInfoEndpoint)

	res, err := r.client.Do(req)
	if err != nil {
		r.SysErr.NewError(r.RootCtx, "WORKER DID NOT ANSWER", system_error.ErrNoResponse, err)
		return
	}
	defer res.Body.Close()

	var body workerResponse
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		r.SysErr.NewError(r.RootCtx, "INVALID RESPONSE FROM WORKER", system_error.ErrInvalidData, err)
		return
	}

	if res.StatusCode != http.StatusCreated || !body.Success {
		r.SysErr.NewError(r.RootCtx, "WORKER REJECTED MASTER INFO", system_error.ErrNoResponse,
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
	err = r.Store.UpdateNode(node)
	if err == nil {
		r.Log.Info("WORKER UPDATED", "id", node.ID, "name", node.NAME, "ip", node.IP, "port", node.PORT)
		return
	}
	if !errors.Is(err, types.ErrNodeNotFound) {
		r.SysErr.NewError(r.RootCtx, "UNABLE TO UPDATE WORKER", system_error.ErrInvalidData, err)
		return
	}

	if err := r.Store.AddNodes(node); err != nil {
		r.SysErr.NewError(r.RootCtx, "UNABLE TO SAVE WORKER", system_error.ErrInvalidData, err)
		return
	}

	r.Log.Info("WORKER SAVED", "id", node.ID, "name", node.NAME, "ip", node.IP, "port", node.PORT)
}
