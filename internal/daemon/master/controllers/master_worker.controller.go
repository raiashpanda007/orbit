package master_controllers

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"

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
	store    *types.STORE
	sysError *system_error.SystemError
	log      *slog.Logger
}

func StartMasterWorkerController(store *types.STORE, sysError *system_error.SystemError, log *slog.Logger) MasterWorkerController {
	return &master_worker_controller{
		store:    store,
		sysError: sysError,
		log:      log,
	}

}

func (r *master_worker_controller) SaveNode(res http.ResponseWriter, req *http.Request) {
	var node types.NODE
	ctx := context.Background()

	err := json.NewDecoder(req.Body).Decode(&node)

	if err != nil {
		r.sysError.NewError(ctx, "Invalid JSON data", 1, err)
		utils.SendError(res, http.StatusBadRequest, "invalid JSON body", err)
		return
	}

	// The worker just reached us, so it is up.
	node.Status = types.ONLINE

	err = r.store.AddNodes(node)
	if err != nil {
		r.sysError.NewError(ctx, "Invalid JSON data", 1, err)
		utils.SendError(res, http.StatusBadRequest, "invalid JSON body", err)
		return
	}

	r.log.Info("NODE CREATED", "id", node.ID)

	utils.SendSuccess(res, http.StatusCreated, "Node saved for master", node.ID)
	return

}

// UpdateNode replaces a saved node (matched by ID) with the worker's latest details.
func (r *master_worker_controller) UpdateNode(res http.ResponseWriter, req *http.Request) {
	ctx := req.Context()

	var node types.NODE
	if err := json.NewDecoder(req.Body).Decode(&node); err != nil {
		r.sysError.NewError(ctx, "INVALID NODE DATA", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusBadRequest, "invalid JSON body", err)
		return
	}
	if node.ID == "" {
		err := errors.New("node id required")
		r.sysError.NewError(ctx, "INVALID NODE DATA", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusBadRequest, "node id required", err)
		return
	}

	// The worker only knows a placeholder IP, so take it from the connection.
	if host, _, err := net.SplitHostPort(req.RemoteAddr); err == nil {
		node.IP = host
	}
	// The worker just reached us, so it is up.
	node.Status = types.ONLINE

	if err := r.store.UpdateNode(node); err != nil {
		if errors.Is(err, types.ErrNodeNotFound) {
			utils.SendError(res, http.StatusNotFound, "node not found", err)
			return
		}
		r.sysError.NewError(ctx, "UNABLE TO UPDATE NODE", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusInternalServerError, "unable to update node", err)
		return
	}

	r.log.Info("NODE UPDATED", "id", node.ID, "ip", node.IP, "port", node.PORT)
	utils.SendSuccess(res, http.StatusOK, "Node updated", node)
}

func (r *master_worker_controller) PingMaster(res http.ResponseWriter, req *http.Request) {
	utils.SendSuccess(res, http.StatusOK, "master is alive", nil)
}

func (r *master_worker_controller) GetMasterInfo(res http.ResponseWriter, req *http.Request) {
	info := r.store.GetInfo()
	info.PAYLOAD = "" // DID Knowingly as what worker will do knowing about other nodes
	utils.SendSuccess(res, http.StatusOK, "master info", info)
}
