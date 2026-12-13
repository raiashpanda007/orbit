package store

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/moby/moby/v2/pkg/namesgenerator"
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
func InitStore(ctx context.Context, role string, log *slog.Logger, sysError *system_error.SystemError, discoverChan chan<- bool, pingInputMsgChan chan types.PingChannelType) (*types.STORE, bool) {
	rawData, flag, err := GetSavedStore(role)
	if err != nil {
		sysError.NewError(ctx, "Unable to read store data", 3, err)
		return nil, false
	}
	// NO SAVED STORE

	// FIRST SPIN UP
	if !flag {
		// Fields set directly only here: the store is new and not shared yet.
		store := &types.STORE{
			STORE_INFO: types.STORE_INFO{
				ID:   uuid.New().String(),
				ROLE: role,
				NAME: namesgenerator.GetRandomName(0),
			},
			PINGING_CHANNEL: pingInputMsgChan,
		}
		// Create a new store
		if role == "master" {
			nodes := []types.NODE{}
			masterPayload := types.MASTER_STORE_PAYLOAD{
				Nodes: nodes,
			}

			// assign store master payload
			if err := store.EncodePayload(masterPayload); err != nil {
				sysError.NewError(ctx, "INVALID JSON", 3, err)
				return nil, false
			}

			wg := &sync.WaitGroup{}

			port := utils.StartRandomPortServer(ctx, wg, sysError, log, master_routes.MasterWorkerRouter(store, sysError, log))

			err = store.AddPort(port)
			if err != nil {
				sysError.NewError(ctx, "UNABLE TO UPDATE THE PORT", 3, err)
				return nil, false
			}

		} else {
			// FIRST GET MACHINE INFO ..
			// Start server on the PORT

			wg := &sync.WaitGroup{}
			port := utils.StartRandomPortServer(ctx, wg, sysError, log, worker_routes.WorkerMaster(store, log, sysError, discoverChan))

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
				sysError.NewError(ctx, "INVALID JSON", 3, err)
				return nil, false
			}

			if err := store.AddPort(port); err != nil {
				sysError.NewError(ctx, "UNABLE TO START SERVER WORKER MASTER ", 3, err)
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
			sysError.NewError(ctx, "UNABLE TO READ THE SAVED DATA PLEASE", 3, err)
			return nil, false
		}
		// Saved statuses are stale after downtime; reconcile and pings set the real ones.
		if err := store.ResetStatuses(); err != nil {
			sysError.NewError(ctx, "UNABLE TO RESET SAVED STATUSES", system_error.ErrFatal, err)
			return nil, false
		}
		// TODO: try to start server on same port and then do further.
		if store.GetInfo().ROLE == "master" {
			wg := &sync.WaitGroup{}
			router := master_routes.MasterWorkerRouter(store, sysError, log)
			savedPort := store.GetInfo().NETWORK_PORT

			port, err := utils.StartServerOnPort(ctx, wg, sysError, log, router, savedPort)
			if errors.Is(err, utils.ErrPortInUse) {
				log.Warn("SAVED PORT IN USE, MOVING TO RANDOM PORT", "port", savedPort)
				port = utils.StartRandomPortServer(ctx, wg, sysError, log, router)
				if port == 0 {
					return nil, false
				}
			} else if err != nil {
				sysError.NewError(ctx, "UNABLE TO START MASTER SERVER", system_error.ErrFatal, err)
				return nil, false
			}

			// Save only if the port changed (busy fallback, or no saved port).
			if port != savedPort {
				if err := store.AddPort(port); err != nil {
					sysError.NewError(ctx, "UNABLE TO UPDATE THE PORT", system_error.ErrFatal, err)
					return nil, false
				}
			}

			master_worker_com.RetryWithWorkers(ctx, log, *sysError, store, pingInputMsgChan)
		} else {
			wg := &sync.WaitGroup{}
			router := worker_routes.WorkerMaster(store, log, sysError, discoverChan)
			savedPort := store.GetInfo().NETWORK_PORT

			port, err := utils.StartServerOnPort(ctx, wg, sysError, log, router, savedPort)
			if errors.Is(err, utils.ErrPortInUse) {
				log.Warn("SAVED PORT IN USE, MOVING TO RANDOM PORT", "port", savedPort)
				port = utils.StartRandomPortServer(ctx, wg, sysError, log, router)
				if port == 0 {
					return nil, false
				}
			} else if err != nil {
				sysError.NewError(ctx, "UNABLE TO START WORKER SERVER", system_error.ErrFatal, err)
				return nil, false
			}

			// Save only if the port changed (busy fallback, or no saved port).
			if port != savedPort {
				if err := store.AddPort(port); err != nil {
					sysError.NewError(ctx, "UNABLE TO UPDATE THE PORT", system_error.ErrFatal, err)
					return nil, false
				}
			}

			// Server is up on the final port, so tell the saved master where we are.
			worker_master_com.RetryWithMaster(ctx, log, *sysError, store, &http.Client{Timeout: 10 * time.Second}, pingInputMsgChan)
		}

		return store, true
	}

}
