package worker_master_controller

import (
	"encoding/json"
	"log/slog"
	"net"
	"net/http"

	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
	"github.com/raiashpanda007/orbit/internal/utils"
)

type WorkerMasterControllerInterface interface {
	SaveMasterInfo(res http.ResponseWriter, req *http.Request)
	UpdateNode(res http.ResponseWriter, req *http.Request)
	HealthCheck(res http.ResponseWriter, req *http.Request)
}

type workerController struct {
	store        *types.STORE
	log          *slog.Logger
	sysError     system_error.SystemError
	discoverChan chan<- bool
}

func MasterController(store *types.STORE, log *slog.Logger, sysError *system_error.SystemError, discoverChan chan<- bool) WorkerMasterControllerInterface {
	return &workerController{
		store:        store,
		log:          log,
		sysError:     *sysError,
		discoverChan: discoverChan,
	}
}

// SaveMasterInfo saves the master's info, stops mDNS and replies with this worker's NODE.
func (r *workerController) SaveMasterInfo(res http.ResponseWriter, req *http.Request) {
	ctx := req.Context()

	var masterInfo types.MASTER_NODE_INFO
	if err := json.NewDecoder(req.Body).Decode(&masterInfo); err != nil {
		r.sysError.NewError(ctx, "INVALID MASTER INFO", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusBadRequest, "invalid JSON body", err)
		return
	}

	// The master doesn't know its own LAN IP, so take it from the connection.
	if masterInfo.IP == "" {
		if host, _, err := net.SplitHostPort(req.RemoteAddr); err == nil {
			masterInfo.IP = host
		}
	}

	// The master just reached us, so it is up.
	masterInfo.STATUS = types.ONLINE

	if err := r.store.AddMasterInfoForWorker(masterInfo); err != nil {
		r.sysError.NewError(ctx, "UNABLE TO SAVE MASTER INFO", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusInternalServerError, "unable to save master info", err)
		return
	}

	r.log.Info("MASTER INFO SAVED", "id", masterInfo.ID, "name", masterInfo.NAME, "ip", masterInfo.IP, "port", masterInfo.NETWORK_PORT)

	// Non-blocking, so a repeat request never hangs if mDNS already stopped.
	select {
	case r.discoverChan <- true:
	default:
	}

	payload, err := r.store.WorkerPayload()
	if err != nil {
		r.sysError.NewError(ctx, "UNABLE TO READ WORKER PAYLOAD", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusInternalServerError, "unable to read worker info", err)
		return
	}

	utils.SendSuccess(res, http.StatusCreated, "MASTER INFO SAVED", payload.Node)
}

// UpdateNode saves the master's CLI edit (name, Total*, metadata) onto this worker's NODE.
func (r *workerController) UpdateNode(res http.ResponseWriter, req *http.Request) {
	ctx := req.Context()

	// NODE_UPDATE has only the editable fields, so status/IP/port/capacity/used can't be changed here.
	var update types.NODE_UPDATE
	if err := json.NewDecoder(req.Body).Decode(&update); err != nil {
		r.sysError.NewError(ctx, "INVALID NODE UPDATE", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusBadRequest, "invalid JSON body", err)
		return
	}

	node, err := r.store.ApplyNodeUpdate(update)
	if err != nil {
		r.sysError.NewError(ctx, "UNABLE TO SAVE NODE UPDATE", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusInternalServerError, "unable to save node update", err)
		return
	}

	r.log.Info("NODE UPDATED BY MASTER", "name", node.NAME, "totalCPU", node.TotalCPU, "totalMemory", node.TotalMemory, "totalStorage", node.TotalStorage)
	utils.SendSuccess(res, http.StatusOK, "Node updated", node)
}

func (r *workerController) HealthCheck(res http.ResponseWriter, req *http.Request) {
	utils.SendSuccess(res, http.StatusOK, "FINE", "")
}
