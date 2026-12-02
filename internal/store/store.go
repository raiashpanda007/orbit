package store

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"

	"github.com/google/uuid"
	"github.com/moby/moby/v2/pkg/namesgenerator"
	master_routes "github.com/raiashpanda007/orbit/internal/daemon/master/routes"
	master_worker_com "github.com/raiashpanda007/orbit/internal/daemon/master/workers"
	worker_routes "github.com/raiashpanda007/orbit/internal/daemon/worker/routes"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
	"github.com/raiashpanda007/orbit/internal/utils"
)

// InitStore builds the store and starts its HTTP server; returns nil on error.
// discoverChan is for the worker's POST /master handler; master passes nil.

func decodeStore(rawBytes []byte, store *types.STORE) error {
	err := json.Unmarshal(rawBytes, store)

	return err
}
func InitStore(ctx context.Context, role string, log *slog.Logger, sysError *system_error.SystemError, discoverChan chan<- bool) *types.STORE {
	rawData, flag, err := GetSavedStore(role)
	if err != nil {
		sysError.NewError(ctx, "Unable to read store data", 3, err)
	}
	// NO SAVED STORE

	// TODO: Check that saved nodes are still available or not
	// TODO: make sure to add logic to try again on the same port .. (when retrieving store infor from the JSON.)

	// FIRST SPIN UP
	if !flag {
		// Fields set directly only here: the store is new and not shared yet.
		store := &types.STORE{
			STORE_INFO: types.STORE_INFO{
				ID:   uuid.New().String(),
				ROLE: role,
				NAME: namesgenerator.GetRandomName(0),
			},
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
				return nil
			}

			wg := &sync.WaitGroup{}

			port := utils.StartRandomPortServer(ctx, wg, sysError, log, master_routes.MasterWorkerRouter(store, sysError, log))

			err = store.AddPort(port)
			if err != nil {
				sysError.NewError(ctx, "UNABLE TO UPDATE THE PORT", 3, err)
				return nil
			}

		} else {
			// FIRST GET MACHINE INFO ..
			// Start server on the PORT

			wg := &sync.WaitGroup{}
			port := utils.StartRandomPortServer(ctx, wg, sysError, log, worker_routes.WorkerMaster(store, log, sysError, discoverChan))

			info := store.GetInfo()

			// TODO: WHEN adding yaml configuration support .. limit of resource rn accquiring  complete machine resource
			node := types.NODE{
				ID:           info.ID,
				NAME:         info.NAME,
				IP:           "127.0.0.1", // master replaces this with the IP it reached us on
				PORT:         port,
				TotalCPU:     1,
				UsedCPU:      0,
				TotalMemory:  1 * 1024 * 1024 * 1024,
				UsedMemory:   0,
				TotalStorage: 1 * 1024 * 1024 * 1024,
				UsedStorage:  0,
			}
			masterInfo := types.MASTER_NODE_INFO{}
			workerPayload := types.NODE_STORE_PAYLOAD{
				Node:       node,
				MasterInfo: masterInfo,
			}

			// Before AddPort, so the saved worker.json has the payload.
			if err := store.EncodePayload(workerPayload); err != nil {
				sysError.NewError(ctx, "INVALID JSON", 3, err)
				return nil
			}

			if err := store.AddPort(port); err != nil {
				sysError.NewError(ctx, "UNABLE TO START SERVER WORKER MASTER ", 3, err)
				return nil
			}

		}

		return store
	} else {
		store := &types.STORE{}
		decodeStore(rawData, store)
		// TODO: try to start server on same port and then do further.
		if store.GetInfo().ROLE == "master" {
			master_worker_com.RetryWithWorkers(ctx, log, *sysError, store)
		}

		return store
	}

}
