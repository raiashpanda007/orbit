package types

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"
)

type NODE struct {
	ID              string   `json:"id"`
	NAME            string   `json:"name"`
	IP              string   `json:"ip"`
	PORT            int      `json:"port"`
	CapacityCPU     float64  `json:"capacityCPU"`
	TotalCPU        float64  `json:"totalCPU"`
	UsedCPU         float64  `json:"usedCPU"`
	CapacityMemory  uint64   `json:"capacityMemory"`
	TotalMemory     uint64   `json:"totalMemory"`
	UsedMemory      uint64   `json:"usedMemory"`
	CapacityStorage uint64   `json:"capacityStorage"`
	TotalStorage    uint64   `json:"totalStorage"`
	UsedStorage     uint64   `json:"usedStorage"`
	MetaData        []string `json:"metadata,omitempty"`
	Status          STATUS   `json:"status"`
}

// NODE_UPDATE is what the master sends a worker after a CLI edit: only the fields the CLI can change.
type NODE_UPDATE struct {
	NAME         string   `json:"name"`
	TotalCPU     float64  `json:"totalCPU"`
	TotalMemory  uint64   `json:"totalMemory"`
	TotalStorage uint64   `json:"totalStorage"`
	MetaData     []string `json:"metadata"`
}

// UpdatePayload picks the CLI-editable fields out of the node.
func (n NODE) UpdatePayload() NODE_UPDATE {
	return NODE_UPDATE{
		NAME:         n.NAME,
		TotalCPU:     n.TotalCPU,
		TotalMemory:  n.TotalMemory,
		TotalStorage: n.TotalStorage,
		MetaData:     n.MetaData,
	}
}

// ApplyTo copies the update onto node (worker side); status, IP, port, capacity and used stay as they are.
func (u NODE_UPDATE) ApplyTo(node *NODE) {
	node.NAME = u.NAME
	node.TotalCPU = u.TotalCPU
	node.TotalMemory = u.TotalMemory
	node.TotalStorage = u.TotalStorage
	node.MetaData = u.MetaData
}

type STATUS string

const (
	ONLINE      STATUS = "ONLINE"
	NO_RESPONSE STATUS = "NO_RESP"
	OFFLINE     STATUS = "OFFLINE"
	UNKNOWN     STATUS = "UNKNOWN" // not checked yet (pinger start, or just restarted)
)

// IsValid reports whether s is one of the known statuses.
func (s STATUS) IsValid() bool {
	switch s {
	case ONLINE, NO_RESPONSE, OFFLINE, UNKNOWN:
		return true
	}
	return false
}

func (n *NODE) Delete() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	endpoint := "http://" + net.JoinHostPort(n.IP, strconv.Itoa(n.PORT)) + "/delete"

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{}
	res, err := client.Do(req)
	if err != nil {
		return false, err
	}

	if res.StatusCode != 201 {
		return false, nil
	}

	return true, nil
}

func (n *NODE) MasterKill() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	endpoint := "http://" + net.JoinHostPort(n.IP, strconv.Itoa(n.PORT)) + "/kill"

	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, endpoint, nil)

	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{}

	res, err := client.Do(req)

	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("worker replied %d to kill", res.StatusCode)
	}
	return nil
}
