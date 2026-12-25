package worker_controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/raiashpanda007/orbit/internal/daemon"
	"github.com/raiashpanda007/orbit/internal/disk"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
	"github.com/raiashpanda007/orbit/internal/utils"
)

type WorkerControllerInterface interface {
	GetWorker(res http.ResponseWriter, req *http.Request)
	UpdateWorker(res http.ResponseWriter, req *http.Request)
	KillWorker(res http.ResponseWriter, req *http.Request)   // THIS ONE WILL KILL ALL PROCESSES ON THIS NODE
	DeleteWorker(res http.ResponseWriter, req *http.Request) // THIS ONE KILLS AS WELL AS DELETE IT SELF FROM THE MASTER
	ShutDownWorker(res http.ResponseWriter, req *http.Request)
}

type workerCLIController struct {
	daemonState daemon.Daemon
}

func InitWorkerCLIController(daemonState daemon.Daemon) WorkerControllerInterface {

	return &workerCLIController{
		daemonState: daemonState,
	}
}

const masterRequestTimeout = 5 * time.Second

// selfUpdateSchema is the CLI's edit of this node: a field left out (nil) stays as it is.
type selfUpdateSchema struct {
	NAME         *string  `json:"name"`
	TotalCPU     *float64 `json:"totalCPU"`
	TotalMemory  *uint64  `json:"totalMemory"`
	TotalStorage *uint64  `json:"totalStorage"`
	MetaData     []string `json:"metadata,omitempty"` // [] clears it
}

// errInvalidSelfUpdate marks an edit that breaks a rule; the controller answers 400.
var errInvalidSelfUpdate = errors.New("invalid node update")

func (r *selfUpdateSchema) isEmpty() bool {
	return r.NAME == nil && r.TotalCPU == nil && r.TotalMemory == nil && r.TotalStorage == nil && r.MetaData == nil
}

// apply checks every sent field against node first, then copies them onto it (same rules as the master CLI).
func (r *selfUpdateSchema) apply(node *types.NODE) error {
	if r.NAME != nil && strings.TrimSpace(*r.NAME) == "" {
		return fmt.Errorf("%w: name can't be empty", errInvalidSelfUpdate)
	}
	if r.TotalCPU != nil {
		if err := checkTotal("CPU", *r.TotalCPU, node.CapacityCPU); err != nil {
			return err
		}
	}
	if r.TotalMemory != nil {
		if err := checkTotal("Memory", *r.TotalMemory, node.CapacityMemory); err != nil {
			return err
		}
	}
	if r.TotalStorage != nil {
		if err := checkTotal("Storage", *r.TotalStorage, node.CapacityStorage); err != nil {
			return err
		}
	}

	if r.NAME != nil {
		node.NAME = strings.TrimSpace(*r.NAME)
	}
	if r.TotalCPU != nil {
		node.TotalCPU = *r.TotalCPU
	}
	if r.TotalMemory != nil {
		node.TotalMemory = *r.TotalMemory
	}
	if r.TotalStorage != nil {
		node.TotalStorage = *r.TotalStorage
	}
	if r.MetaData != nil {
		node.MetaData = r.MetaData
	}
	return nil
}

// checkTotal: a Total must be at least 1 and at most the machine's Capacity.
func checkTotal[T float64 | uint64](field string, total, capacity T) error {
	if total < 1 {
		return fmt.Errorf("%w: total%s must be at least 1", errInvalidSelfUpdate, field)
	}
	if total > capacity {
		return fmt.Errorf("%w: total%s %v is above capacity%s %v", errInvalidSelfUpdate, field, total, field, capacity)
	}
	return nil
}

// callMaster sends body (nil for none) to the saved master; errors on a non-2xx or success=false reply.
func callMaster(ctx context.Context, master types.MASTER_NODE_INFO, method, path string, body any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}

	ctx, cancel := context.WithTimeout(ctx, masterRequestTimeout)
	defer cancel()

	url := "http://" + net.JoinHostPort(master.IP, strconv.Itoa(master.NETWORK_PORT)) + path
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()

	var reply types.RESPONSE
	if err := json.NewDecoder(res.Body).Decode(&reply); err != nil {
		return fmt.Errorf("master answered %d: %w", res.StatusCode, err)
	}
	if res.StatusCode/100 != 2 || !reply.Success {
		return fmt.Errorf("master answered %d: %s %s", res.StatusCode, reply.Message, reply.Error)
	}
	return nil
}

// replyAndStop flushes the reply before stopping the daemon, since main doesn't wait for the servers.
func (r *workerCLIController) replyAndStop(res http.ResponseWriter, status int, message string, cause error) {
	utils.SendSuccess(res, status, message, nil)
	_ = http.NewResponseController(res).Flush()
	r.daemonState.RootCtxCancel(cause)
}

// GetWorker returns this worker's node and its saved master.
func (r *workerCLIController) GetWorker(res http.ResponseWriter, req *http.Request) {
	payload, err := r.daemonState.Store.WorkerPayload()
	if err != nil {
		r.daemonState.SysErr.NewError(req.Context(), "UNABLE TO READ WORKER PAYLOAD", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusInternalServerError, "unable to read worker info", err)
		return
	}
	// The running server's port is the truth; Node.PORT may still hold the old one.
	payload.Node.PORT = r.daemonState.Store.GetInfo().NETWORK_PORT
	utils.SendSuccess(res, http.StatusOK, "WORKER INFO", payload)
}

// UpdateWorker applies the CLI's edit to this node, saves it, then sends the saved node to the master.
func (r *workerCLIController) UpdateWorker(res http.ResponseWriter, req *http.Request) {
	ctx := req.Context()
	store := r.daemonState.Store

	var edit selfUpdateSchema
	decoder := json.NewDecoder(req.Body)
	// Rejects fields the CLI can't edit (status, ip, ...) instead of silently ignoring them.
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&edit); err != nil {
		utils.SendError(res, http.StatusBadRequest, "invalid JSON body", err)
		return
	}
	if edit.isEmpty() {
		utils.SendError(res, http.StatusBadRequest, "nothing to update", nil)
		return
	}

	payload, err := store.WorkerPayload()
	if err != nil {
		r.daemonState.SysErr.NewError(ctx, "UNABLE TO READ WORKER PAYLOAD", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusInternalServerError, "unable to read worker info", err)
		return
	}

	node := payload.Node
	if err := edit.apply(&node); err != nil {
		utils.SendError(res, http.StatusBadRequest, "invalid node update", err)
		return
	}

	saved, err := store.ApplyNodeUpdate(node.UpdatePayload())
	if err != nil {
		r.daemonState.SysErr.NewError(ctx, "UNABLE TO SAVE NODE UPDATE", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusInternalServerError, "unable to save node update", err)
		return
	}
	r.daemonState.Log.Info("NODE UPDATED FROM WORKER CLI", "name", saved.NAME, "totalCPU", saved.TotalCPU, "totalMemory", saved.TotalMemory, "totalStorage", saved.TotalStorage)

	// Never paired: no master to tell.
	if payload.MasterInfo.ID == "" {
		utils.SendSuccess(res, http.StatusOK, "Node updated, no master yet", saved)
		return
	}

	// The running server's port is the truth; Node.PORT may still hold the old one.
	saved.PORT = store.GetInfo().NETWORK_PORT
	if err := callMaster(ctx, payload.MasterInfo, http.MethodPut, "/node", saved); err != nil {
		r.daemonState.SysErr.NewError(ctx, "MASTER DID NOT ACCEPT NODE UPDATE", system_error.ErrNoResponse, err)
		utils.SendSuccess(res, http.StatusPartialContent, "Node updated here, master not updated (it gets it on this worker's next restart)", saved)
		return
	}

	utils.SendSuccess(res, http.StatusOK, "Node updated", saved)
}

// KillWorker stops everything on this node: its workloads, then this daemon. Saved data is kept.
func (r *workerCLIController) KillWorker(res http.ResponseWriter, req *http.Request) {
	// TODO: kill this node's workloads here once they exist.
	id := r.daemonState.Store.GetInfo().ID
	r.daemonState.Log.Info("WORKER KILLED FROM CLI", "id", id)
	r.replyAndStop(res, http.StatusOK, "KILLED WORKER WITH ID "+id, errors.New("CLI KILLED WORKER"))
}

// DeleteWorker removes this node from the master, wipes ~/.orbit, then stops the daemon.
func (r *workerCLIController) DeleteWorker(res http.ResponseWriter, req *http.Request) {
	ctx := req.Context()
	store := r.daemonState.Store
	id := store.GetInfo().ID

	payload, err := store.WorkerPayload()
	if err != nil {
		r.daemonState.SysErr.NewError(ctx, "UNABLE TO READ WORKER PAYLOAD", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusInternalServerError, "unable to read worker info", err)
		return
	}

	status, message := http.StatusOK, "DELETED WORKER WITH ID "+id
	// Never paired: no master to tell.
	if payload.MasterInfo.ID != "" {
		// TODO: master needs DELETE /node?id= that only drops the node (no call back to this worker).
		if err := callMaster(ctx, payload.MasterInfo, http.MethodDelete, "/node?id="+id, nil); err != nil {
			r.daemonState.SysErr.NewError(ctx, "MASTER DID NOT REMOVE THIS NODE", system_error.ErrNoResponse, err)
			status, message = http.StatusPartialContent, "DELETED WORKER WITH ID "+id+", MASTER NOT TOLD, DELETE IT THERE TOO"
		}
	}

	if err := disk.CleanResource(); err != nil {
		r.daemonState.SysErr.NewError(ctx, "CAN'T CLEAN UP DISK RESOURCE", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusInternalServerError, "CAN'T CLEAN UP DISK RESOURCE", err)
		return
	}

	r.daemonState.Log.Info("WORKER DELETED FROM CLI", "id", id, "status", status)
	r.replyAndStop(res, status, message, errors.New("CLI DELETED WORKER"))
}

// ShutDownWorker stops this daemon and keeps its data; the master's pinger marks it OFFLINE.
func (r *workerCLIController) ShutDownWorker(res http.ResponseWriter, req *http.Request) {
	id := r.daemonState.Store.GetInfo().ID
	r.daemonState.Log.Info("WORKER SHUT DOWN FROM CLI", "id", id)
	r.replyAndStop(res, http.StatusOK, "SHUT DOWN WORKER WITH ID "+id, errors.New("CLI SHUT DOWN WORKER"))
}
