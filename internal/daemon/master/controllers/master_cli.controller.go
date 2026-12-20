package master_controllers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	master_mdns "github.com/raiashpanda007/orbit/internal/daemon/master/mdns"
	master_worker_com "github.com/raiashpanda007/orbit/internal/daemon/master/workers"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
	"github.com/raiashpanda007/orbit/internal/utils"
)

type MasterCLIcontroller interface {
	GetMasterInfo(res http.ResponseWriter, req *http.Request)
	// UpdateMasterInfo(res http.ResponseWriter, req *http.Request)
	GetNode(res http.ResponseWriter, req *http.Request)
	UpdateNode(res http.ResponseWriter, req *http.Request)
	DiscoverNodes(res http.ResponseWriter, req *http.Request)
	DeleteNode(res http.ResponseWriter, req *http.Request)
}

// nodeUpdateSchema is the CLI's node edit: a field left out (nil) stays as it is.
type nodeUpdateSchema struct {
	NAME         *string  `json:"name"`
	TotalCPU     *float64 `json:"totalCPU"`
	TotalMemory  *uint64  `json:"totalMemory"`
	TotalStorage *uint64  `json:"totalStorage"`
	MetaData     []string `json:"metadata,omitempty"` // [] clears it
}

// errInvalidNodeUpdate marks an edit that breaks a rule; the controller answers 400.
var errInvalidNodeUpdate = errors.New("invalid node update")

func (r *nodeUpdateSchema) isEmpty() bool {
	return r.NAME == nil && r.TotalCPU == nil && r.TotalMemory == nil && r.TotalStorage == nil && r.MetaData == nil
}

// updateNode checks every sent field against node first, then copies them onto it.
func (r *nodeUpdateSchema) updateNode(node *types.NODE) error {
	if r.NAME != nil && strings.TrimSpace(*r.NAME) == "" {
		return fmt.Errorf("%w: name can't be empty", errInvalidNodeUpdate)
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
		return fmt.Errorf("%w: total%s must be at least 1", errInvalidNodeUpdate, field)
	}
	if total > capacity {
		return fmt.Errorf("%w: total%s %v is above capacity%s %v", errInvalidNodeUpdate, field, total, field, capacity)
	}
	return nil
}

func getNodeList(store *types.STORE) ([]types.NODE, error) {
	masterPayload, err := store.MasterPayload()
	if err != nil {
		return nil, err
	}
	return masterPayload.Nodes, nil
}
func convertListMP(list []types.NODE) map[string]types.NODE {
	res := make(map[string]types.NODE)
	for _, item := range list {
		res[item.ID] = item
	}
	return res
}

func getNewNodeList(oldList, newList []types.NODE) []types.NODE {
	newNodes := []types.NODE{}
	oldListMap := convertListMP(oldList)
	newListMap := convertListMP(newList)

	for key, value := range newListMap {
		_, ok := oldListMap[key]
		if !ok {
			newNodes = append(newNodes, value)
		}
	}

	return newNodes
}

type masterCliController struct {
	store    *types.STORE
	sysError *system_error.SystemError
	log      *slog.Logger
	rootCtx  context.Context
}

func InitMasterCLIController(store *types.STORE, sysError *system_error.SystemError, log *slog.Logger, rootCtx context.Context) MasterCLIcontroller {
	return &masterCliController{
		store:    store,
		sysError: sysError,
		log:      log,
		rootCtx:  rootCtx,
	}
}

func (r *masterCliController) GetMasterInfo(res http.ResponseWriter, req *http.Request) {
	r.log.Info("CLI GET MASTER INFO CALLED")
	utils.SendSuccess(res, http.StatusOK, "MASTER STATUS", r.store.GetInfo())
	return
}

func (r *masterCliController) GetNode(res http.ResponseWriter, req *http.Request) {
	var nodeId string = req.URL.Query().Get("id")

	payload, err := r.store.MasterPayload()
	if err != nil {
		r.sysError.NewError(r.rootCtx, "UNABLE TO RETRIEVE NODE LIST", 2, err)
		utils.SendError(res, http.StatusInternalServerError, "Unable to read nodes list", err)
	}
	if nodeId != "" {
		for _, node := range payload.Nodes {
			if nodeId == node.ID {
				utils.SendSuccess(res, http.StatusOK, "FOUND NODE", node)
				return
			}
		}
		utils.SendError(res, http.StatusNotFound, "Node of node id "+nodeId+"not found", nil)
		return
	}

	utils.SendSuccess(res, http.StatusOK, "List of Nodes fetched", payload)
	return

}

// UpdateNode applies the CLI's edit to node ?id= (only the sent fields change) and returns the saved node.
func (r *masterCliController) UpdateNode(res http.ResponseWriter, req *http.Request) {
	var newNodeData nodeUpdateSchema
	var nodeId string = req.URL.Query().Get("id")
	if nodeId == "" {
		utils.SendError(res, http.StatusBadRequest, "node id required", nil)
		return
	}

	decoder := json.NewDecoder(req.Body)
	// Rejects fields the CLI can't edit (status, ip, ...) instead of silently ignoring them.
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&newNodeData); err != nil {
		utils.SendError(res, http.StatusBadRequest, "invalid JSON body", err)
		return
	}
	if newNodeData.isEmpty() {
		utils.SendError(res, http.StatusBadRequest, "nothing to update", nil)
		return
	}

	// The worker gets the edit first; the master saves only if the worker accepts it.
	updated, err := r.store.EditNode(req.Context(), nodeId, newNodeData.updateNode)
	switch {
	case err == nil:
	case errors.Is(err, types.ErrNodeNotFound):
		utils.SendError(res, http.StatusNotFound, "node not found", err)
		return
	case errors.Is(err, errInvalidNodeUpdate):
		utils.SendError(res, http.StatusBadRequest, "invalid node update", err)
		return
	case errors.Is(err, types.ErrWorkerUpdate):
		r.sysError.NewError(r.rootCtx, "WORKER DID NOT ACCEPT NODE UPDATE", system_error.ErrNoResponse, err)
		utils.SendError(res, http.StatusBadGateway, "worker did not accept the update, nothing saved", err)
		return
	default:
		r.sysError.NewError(r.rootCtx, "UNABLE TO UPDATE NODE", system_error.ErrInvalidData, err)
		utils.SendError(res, http.StatusInternalServerError, "unable to update node", err)
		return
	}

	r.log.Info("NODE UPDATED FROM CLI", "id", nodeId)
	utils.SendSuccess(res, http.StatusOK, "Node updated", updated)
}

func (r *masterCliController) DiscoverNodes(res http.ResponseWriter, req *http.Request) {
	oldMasterPayload, err := r.store.MasterPayload()
	if err != nil {
		utils.SendError(res, http.StatusInternalServerError, "Internal server error", nil)
		r.sysError.NewError(r.rootCtx, "Unable to load master store payload", 3, err)
		return
	}

	masterWorkerManager := master_worker_com.InitWorkerManager(r.rootCtx, r.store, r.log, r.sysError)
	// THIS IS LEFT PURPOSE FULLY
	master_mdns.Discover(req.Context(), r.log, r.sysError, masterWorkerManager)
	select {
	case <-time.After(2 * time.Second):
	case <-req.Context().Done():
		return
	}

	newMasterPayload, err := r.store.MasterPayload()
	newList := getNewNodeList(oldMasterPayload.Nodes, newMasterPayload.Nodes)

	if len(newList) != 0 {
		utils.SendSuccess(res, http.StatusOK, "No New list found", newList)
		return
	}

	utils.SendSuccess(res, http.StatusCreated, string(len(newList))+" new nodes found", newList)
}

func (r *masterCliController) DeleteNode(res http.ResponseWriter, req *http.Request) {
	id := req.URL.Query().Get("id")

	flag, err := r.store.DeleteNode(id)

	if !flag {
		if err != nil {
			if err == types.ErrNodeNotFound {
				utils.SendError(res, http.StatusNotFound, "No node found for id "+id, err)
				return
			}
			utils.SendError(res, http.StatusInternalServerError, "INTERNAL SERVER ERROR", err)
			return

		}
		utils.SendSuccess(res, http.StatusPartialContent, "NODE ONLY DELETED ON MASTER CAN'T DELETE NODE MACHINE AND KILL NODE DAEMON", nil)
		return
	}
	utils.SendSuccess(res, http.StatusOK, "DELETION OF NODE IS SUCCESSFULL", nil)
}
