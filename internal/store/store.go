package store

import (
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/moby/moby/v2/pkg/namesgenerator"
	"github.com/raiashpanda007/orbit/internal/daemon"
	master_routes "github.com/raiashpanda007/orbit/internal/daemon/master/routes"
	master_worker_com "github.com/raiashpanda007/orbit/internal/daemon/master/workers"
	worker_master_com "github.com/raiashpanda007/orbit/internal/daemon/worker/master"
	worker_routes "github.com/raiashpanda007/orbit/internal/daemon/worker/routes"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
	"github.com/raiashpanda007/orbit/internal/utils"
)

// InitStore builds the store and starts its HTTP server; returns nil on error.
// discoverChan is for the worker's POST /master handler; master passes nil.
// The bool is true when a saved store was loaded (a restart), false on a first start.

func decodeStore(rawBytes []byte, store *types.STORE) error {
	err := json.Unmarshal(rawBytes, &store.STORE_INFO)
	return err
}
func InitStore(daemonState *daemon.Daemon, discoverChan chan<- bool, pingInputMsgChan chan types.PingChannelType) (*types.STORE, bool) {
	rawData, flag, err := GetSavedStore(daemonState.Role)
	if err != nil {
		daemonState.SysErr.NewError(daemonState.RootCtx, "Unable to read store data", 3, err)
		return nil, false
	}
	// NO SAVED STORE

	// FIRST SPIN UP
	if !flag {
		// Fields set directly only here: the store is new and not shared yet.
		store := &types.STORE{
			STORE_INFO: types.STORE_INFO{
				ID:   uuid.New().String(),
				ROLE: daemonState.Role,
				NAME: namesgenerator.GetRandomName(0),
			},
			PINGING_CHANNEL: pingInputMsgChan,
		}
		daemonState.Store = store // before the server starts: its handlers read daemonState.Store
		// Create a new store
		if daemonState.Role == "master" {
			nodes := []types.NODE{}
			masterPayload := types.MASTER_STORE_PAYLOAD{
				Nodes: nodes,
			}

			// assign store master payload
			if err := store.EncodePayload(masterPayload); err != nil {
				daemonState.SysErr.NewError(daemonState.RootCtx, "INVALID JSON", 3, err)
				return nil, false
			}

			wg := &sync.WaitGroup{}

			port := utils.StartRandomPortServer(daemonState, wg, master_routes.MasterWorkerRouter(daemonState))

			err = store.AddPort(port)
			if err != nil {
				daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO UPDATE THE PORT", 3, err)
				return nil, false
			}

		} else {
			// FIRST GET MACHINE INFO ..
			// Start server on the PORT

			wg := &sync.WaitGroup{}
			port := utils.StartRandomPortServer(daemonState, wg, worker_routes.WorkerMaster(daemonState, discoverChan))

			info := store.GetInfo()

			// TODO: WHEN adding yaml configuration support .. limit of resource rn accquiring  complete machine resource
			node := types.NODE{
				ID:              info.ID,
				NAME:            info.NAME,
				IP:              "127.0.0.1", // TODO: (start when writing the cgroups code)master replaces this with the IP it reached us on
				PORT:            port,
				TotalCPU:        1,
				UsedCPU:         0,
				TotalMemory:     1 * 1024 * 1024 * 1024,
				UsedMemory:      0,
				TotalStorage:    1 * 1024 * 1024 * 1024,
				CapacityCPU:     1,
				CapacityMemory:  1 * 1024 * 1024 * 1024,
				CapacityStorage: 1 * 1024 * 1024 * 1024,
				UsedStorage:     0,
			}
			masterInfo := types.MASTER_NODE_INFO{}
			workerPayload := types.NODE_STORE_PAYLOAD{
				Node:       node,
				MasterInfo: masterInfo,
			}

			// Before AddPort, so the saved worker.json has the payload.
			if err := store.EncodePayload(workerPayload); err != nil {
				daemonState.SysErr.NewError(daemonState.RootCtx, "INVALID JSON", 3, err)
				return nil, false
			}

			if err := store.AddPort(port); err != nil {
				daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO START SERVER WORKER MASTER ", 3, err)
				return nil, false
			}

		}

		return store, false
	} else {
		store := &types.STORE{
			PINGING_CHANNEL: pingInputMsgChan,
		}
		err := decodeStore(rawData, store)
		if err != nil {
			daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO READ THE SAVED DATA PLEASE", 3, err)
			return nil, false
		}
		daemonState.Store = store // before the server starts: its handlers read daemonState.Store
		// Saved statuses are stale after downtime; reconcile and pings set the real ones.
		if err := store.ResetStatuses(); err != nil {
			daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO RESET SAVED STATUSES", system_error.ErrFatal, err)
			return nil, false
		}
		// TODO: try to start server on same port and then do further.
		if store.GetInfo().ROLE == "master" {
			wg := &sync.WaitGroup{}
			router := master_routes.MasterWorkerRouter(daemonState)
			savedPort := store.GetInfo().NETWORK_PORT

			port, err := utils.StartServerOnPort(daemonState, wg, router, savedPort)
			if errors.Is(err, utils.ErrPortInUse) {
				daemonState.Log.Warn("SAVED PORT IN USE, MOVING TO RANDOM PORT", "port", savedPort)
				port = utils.StartRandomPortServer(daemonState, wg, router)
				if port == 0 {
					return nil, false
				}
			} else if err != nil {
				daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO START MASTER SERVER", system_error.ErrFatal, err)
				return nil, false
			}

			// Save only if the port changed (busy fallback, or no saved port).
			if port != savedPort {
				if err := store.AddPort(port); err != nil {
					daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO UPDATE THE PORT", system_error.ErrFatal, err)
					return nil, false
				}
			}

			master_worker_com.RetryWithWorkers(daemonState, pingInputMsgChan)
		} else {
			wg := &sync.WaitGroup{}
			router := worker_routes.WorkerMaster(daemonState, discoverChan)
			savedPort := store.GetInfo().NETWORK_PORT

			port, err := utils.StartServerOnPort(daemonState, wg, router, savedPort)
			if errors.Is(err, utils.ErrPortInUse) {
				daemonState.Log.Warn("SAVED PORT IN USE, MOVING TO RANDOM PORT", "port", savedPort)
				port = utils.StartRandomPortServer(daemonState, wg, router)
				if port == 0 {
					return nil, false
				}
			} else if err != nil {
				daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO START WORKER SERVER", system_error.ErrFatal, err)
				return nil, false
			}

			// Save only if the port changed (busy fallback, or no saved port).
			if port != savedPort {
				if err := store.AddPort(port); err != nil {
					daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO UPDATE THE PORT", system_error.ErrFatal, err)
					return nil, false
				}
			}

			// Server is up on the final port, so tell the saved master where we are.
			worker_master_com.RetryWithMaster(daemonState, &http.Client{Timeout: 10 * time.Second}, pingInputMsgChan)
		}

		return store, true
	}

}
