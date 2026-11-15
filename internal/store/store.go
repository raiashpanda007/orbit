package store

import (
	"context"
	"log/slog"
	"sync"

	"github.com/google/uuid"
	"github.com/moby/moby/v2/pkg/namesgenerator"
	system_error "github.com/raiashpanda007/orbit/internal/error"
)

type STORE struct {
	ID      string `json:"id"`
	ROLE    string `json:"role"`
	NAME    string `json:"name"`
	PAYLOAD string `json:"payload"`
	mu      sync.RWMutex
}

type MASTER_STORE_PAYLOAD struct {
	Nodes []NODE `json:"nodes"`
}
type NODE_STORE_PAYLOAD struct {
	Node NODE `json:"node"`
}

type NODE struct {
	ID       string   `json:"id"`
	NAME     string   `json:"name"`
	IP       string   `json:"ip"`
	PORT     int      `json:"port"`
	CPU      float32  `json:"cpu"`
	MEM      float32  `json:"memory"`
	STORAGE  float32  `json:"storage"`
	MetaData []string `json:"metadata,omitempty"`
}

func InitStore(ctx context.Context, role string, log slog.Logger, sysError system_error.SystemError) {
	val, flag, err := GetSavedStore(role)
	if err != nil {
		sysError.NewError(ctx, "Unable to read store data", 3, err)
	}

	if !flag {
		store := &STORE{
			ID:   uuid.New().String(),
			ROLE: role,
			NAME: namesgenerator.GetRandomName(0),
		}
		// Create a new store
		if role == "master" {
			// Now find the nodes ...
			// First start server (that will recieve msg from nodes .. )
			// Second start discovery .. and get nodes ..
			// bring them in memory then
			// Then ping the node .. and get data ..

		}

	}

}
