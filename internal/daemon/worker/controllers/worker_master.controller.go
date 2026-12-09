package worker_master_controller

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
	"github.com/raiashpanda007/orbit/internal/utils"
)

type WorkerMasterControllerInterface interface {
	SaveMasterInfo(res http.ResponseWriter, req *http.Request)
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

	decoded, err := r.store.DecodePayload()
	if err != nil {
		r.sysError.NewError(ctx, "UNABLE TO READ WORKER PAYLOAD", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusInternalServerError, "unable to read worker info", err)
		return
	}
	payload, ok := decoded.(*types.NODE_STORE_PAYLOAD)
	if !ok {
		err := fmt.Errorf("store payload is %T, not a worker payload", decoded)
		r.sysError.NewError(ctx, "UNABLE TO READ WORKER PAYLOAD", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusInternalServerError, "unable to read worker info", err)
		return
	}

	utils.SendSuccess(res, http.StatusCreated, "MASTER INFO SAVED", payload.Node)
}

func (r *workerController) HealthCheck(res http.ResponseWriter, req *http.Request) {
	utils.SendSuccess(res, http.StatusOK, "FINE", "")
}
