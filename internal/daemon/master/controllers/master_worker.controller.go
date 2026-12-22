package master_controllers

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"

	"github.com/raiashpanda007/orbit/internal/daemon"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
	"github.com/raiashpanda007/orbit/internal/utils"
)

type MasterWorkerController interface {
	SaveNode(res http.ResponseWriter, req *http.Request)
	UpdateNode(res http.ResponseWriter, req *http.Request)
	PingMaster(res http.ResponseWriter, req *http.Request)
	GetMasterInfo(res http.ResponseWriter, req *http.Request)
}

type master_worker_controller struct {
	*daemon.Daemon
}

func StartMasterWorkerController(daemonState *daemon.Daemon) MasterWorkerController {
	return &master_worker_controller{Daemon: daemonState}
}

func (r *master_worker_controller) SaveNode(res http.ResponseWriter, req *http.Request) {
	var node types.NODE
	ctx := r.RootCtx

	err := json.NewDecoder(req.Body).Decode(&node)

	if err != nil {
		r.SysErr.NewError(ctx, "Invalid JSON data", 1, err)
		utils.SendError(res, http.StatusBadRequest, "invalid JSON body", err)
		return
	}

	// The worker just reached us, so it is up.
	node.Status = types.ONLINE

	err = r.Store.AddNodes(node)
	if err != nil {
		r.SysErr.NewError(ctx, "Invalid JSON data", 1, err)
		utils.SendError(res, http.StatusBadRequest, "invalid JSON body", err)
		return
	}

	r.Log.Info("NODE CREATED", "id", node.ID)

	utils.SendSuccess(res, http.StatusCreated, "Node saved for master", node.ID)
	return

}

// UpdateNode replaces a saved node (matched by ID) with the worker's latest details.
func (r *master_worker_controller) UpdateNode(res http.ResponseWriter, req *http.Request) {
	ctx := req.Context()

	var node types.NODE
	if err := json.NewDecoder(req.Body).Decode(&node); err != nil {
		r.SysErr.NewError(ctx, "INVALID NODE DATA", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusBadRequest, "invalid JSON body", err)
		return
	}
	if node.ID == "" {
		err := errors.New("node id required")
		r.SysErr.NewError(ctx, "INVALID NODE DATA", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusBadRequest, "node id required", err)
		return
	}

	// The worker only knows a placeholder IP, so take it from the connection.
	if host, _, err := net.SplitHostPort(req.RemoteAddr); err == nil {
		node.IP = host
	}
	// The worker just reached us, so it is up.
	node.Status = types.ONLINE

	if err := r.Store.UpdateNode(node); err != nil {
		if errors.Is(err, types.ErrNodeNotFound) {
			utils.SendError(res, http.StatusNotFound, "node not found", err)
			return
		}
		r.SysErr.NewError(ctx, "UNABLE TO UPDATE NODE", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusInternalServerError, "unable to update node", err)
		return
	}

	r.Log.Info("NODE UPDATED", "id", node.ID, "ip", node.IP, "port", node.PORT)
	utils.SendSuccess(res, http.StatusOK, "Node updated", node)
}

func (r *master_worker_controller) PingMaster(res http.ResponseWriter, req *http.Request) {
	utils.SendSuccess(res, http.StatusOK, "master is alive", nil)
}

func (r *master_worker_controller) GetMasterInfo(res http.ResponseWriter, req *http.Request) {
	info := r.Store.GetInfo()
	info.PAYLOAD = "" // DID Knowingly as what worker will do knowing about other nodes
	utils.SendSuccess(res, http.StatusOK, "master info", info)
}
