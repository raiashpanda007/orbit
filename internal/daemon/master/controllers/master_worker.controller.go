package master_controllers

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
	"github.com/raiashpanda007/orbit/internal/utils"
)

type MasterWorkerController interface {
	SaveNode(res http.ResponseWriter, req *http.Request)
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

	err = r.store.AddNodes(node)
	if err != nil {
		r.sysError.NewError(ctx, "Invalid JSON data", 1, err)
		utils.SendError(res, http.StatusBadRequest, "invalid JSON body", err)
		return
	}

	r.log.Info("NODE WITH NODE ID :: ", node.ID, "CREATED")

	utils.SendSuccess(res, http.StatusCreated, "Node saved for master", node.ID)
	return

}

func (r *master_worker_controller) PingMaster(res http.ResponseWriter, req *http.Request) {
	utils.SendSuccess(res, http.StatusOK, "master is alive", nil)
}

func (r *master_worker_controller) GetMasterInfo(res http.ResponseWriter, req *http.Request) {
	info := r.store.GetInfo()
	info.PAYLOAD = "" // DID Knowingly as what worker will do knowing about other nodes
	utils.SendSuccess(res, http.StatusOK, "master info", info)
}
