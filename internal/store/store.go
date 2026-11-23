package store

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"

	"github.com/google/uuid"
	"github.com/moby/moby/v2/pkg/namesgenerator"
	master_routes "github.com/raiashpanda007/orbit/internal/daemon/master/routes"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
	"github.com/raiashpanda007/orbit/internal/utils"
)

func InitStore(ctx context.Context, role string, log *slog.Logger, sysError *system_error.SystemError) {
	_, flag, err := GetSavedStore(role)
	if err != nil {
		sysError.NewError(ctx, "Unable to read store data", 3, err)
	}
	// NO SAVED STORE

	// TODO: Check that saved nodes are still available or not
	// TODO: make sure to add logic to try again on the same port .. (when retrieving store infor from the JSON.)
	if !flag {
		store := &types.STORE{
			ID:   uuid.New().String(),
			ROLE: role,
			NAME: namesgenerator.GetRandomName(0),
		}
		// Create a new store
		if role == "master" {
			// First start server (that will recieve msg from nodes .. ) DONE.
			// Second start discovery .. and get nodes ..
			// bring them in memory then
			// Then ping the node .. and get data ..
			nodes := []types.NODE{}
			masterPayload := types.MASTER_STORE_PAYLOAD{
				Nodes: nodes,
			}

			masterPayloadByte, err := json.Marshal(masterPayload)

			msPayloadStr := string(masterPayloadByte)

			// assign store master payload

			store.PAYLOAD = msPayloadStr

			if err != nil {
				sysError.NewError(ctx, "INVALID JSON", 3, err)
				return
			}

			wg := &sync.WaitGroup{}

			port := utils.StartRandomPortServer(ctx, wg, sysError, log, master_routes.MasterWorkerRouter(store, sysError, log))

			err = store.AddPort(port)
			if err != nil {
				sysError.NewError(ctx, "UNABLE TO UPDATE THE PORT", 3, err)
				return
			}

		}

	}

}
