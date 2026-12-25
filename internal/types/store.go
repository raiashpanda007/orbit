package types

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/raiashpanda007/orbit/internal/disk"
)

const storeDIRName = ".orbit"

// STORE_INFO is the store's data without the lock; GetInfo returns a copy of it.
type STORE_INFO struct {
	ID           string `json:"id"`
	ROLE         string `json:"role"`
	NAME         string `json:"name"`
	PAYLOAD      string `json:"payload,omitempty"`
	IP           string `json:"ip"`
	NETWORK_PORT int    `json:"networkPort"`
}

// STORE is the shared store; mu guards the embedded STORE_INFO.
type STORE struct {
	STORE_INFO
	mu              sync.RWMutex
	editMu          sync.Mutex // serializes EditNode calls (held across the worker call; mu isn't)
	PINGING_CHANNEL chan PingChannelType
}

type MASTER_STORE_PAYLOAD struct {
	Nodes []NODE `json:"nodes"`
}

type MASTER_NODE_INFO struct {
	ID           string `json:"id"`
	NAME         string `json:"name"`
	IP           string `json:"ip"`
	NETWORK_PORT int    `json:"port"`
	STATUS       STATUS `json:"status"`
}

type NODE_STORE_PAYLOAD struct {
	Node       NODE             `json:"node"`
	MasterInfo MASTER_NODE_INFO `json:"master"`
}

func (s *STORE) save() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("find home directory: %w", err)
	}
	dir := filepath.Join(home, storeDIRName)
	path := filepath.Join(dir, strings.ToLower(s.ROLE)+".json")

	storeByte, err := json.Marshal(s.STORE_INFO)

	if err != nil {
		return err
	}

	err = disk.SaveDisk(storeByte, path)

	if err != nil {
		return err
	}
	return nil
}

func payloadStructForRole(role string) (any, error) {
	switch strings.ToLower(role) {
	case "master":
		return &MASTER_STORE_PAYLOAD{}, nil
	case "worker":
		return &NODE_STORE_PAYLOAD{}, nil
	default:
		return nil, fmt.Errorf("invalid store role %q: must be master or worker", role)
	}
}

// decodePayload turns PAYLOAD JSON into the role's Go struct. Caller must hold s.mu.
func (s *STORE) decodePayload() (any, error) {
	target, err := payloadStructForRole(s.ROLE)
	if err != nil {
		return nil, err
	}
	if s.PAYLOAD == "" {
		return target, nil
	}
	if err := json.Unmarshal([]byte(s.PAYLOAD), target); err != nil {
		return nil, err
	}
	return target, nil
}

// encodePayload writes a role payload struct as JSON into PAYLOAD. Caller must hold s.mu.
func (s *STORE) encodePayload(payload any) error {
	switch strings.ToLower(s.ROLE) {
	case "master":
		switch payload.(type) {
		case MASTER_STORE_PAYLOAD, *MASTER_STORE_PAYLOAD:
		default:
			return fmt.Errorf("master store payload must be MASTER_STORE_PAYLOAD")
		}
	case "worker":
		switch payload.(type) {
		case NODE_STORE_PAYLOAD, *NODE_STORE_PAYLOAD:
		default:
			return fmt.Errorf("worker store payload must be NODE_STORE_PAYLOAD")
		}
	default:
		return fmt.Errorf("invalid store role %q: must be master or worker", s.ROLE)
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	s.PAYLOAD = string(raw)
	return nil
}

// payloadAs decodes PAYLOAD and checks it is a T (errors if the role doesn't match). Caller must hold s.mu.
func payloadAs[T MASTER_STORE_PAYLOAD | NODE_STORE_PAYLOAD](s *STORE) (T, error) {
	var zero T
	decoded, err := s.decodePayload()
	if err != nil {
		return zero, err
	}
	payload, ok := decoded.(*T)
	if !ok {
		return zero, fmt.Errorf("store role %q has no %T", s.ROLE, zero)
	}
	return *payload, nil
}

// MasterPayload returns a copy of the master's PAYLOAD; errors on a worker store.
func (s *STORE) MasterPayload() (MASTER_STORE_PAYLOAD, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return payloadAs[MASTER_STORE_PAYLOAD](s)
}

// WorkerPayload returns a copy of the worker's PAYLOAD; errors on a master store.
func (s *STORE) WorkerPayload() (NODE_STORE_PAYLOAD, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return payloadAs[NODE_STORE_PAYLOAD](s)
}

// EncodePayload sets PAYLOAD from a MASTER_STORE_PAYLOAD or NODE_STORE_PAYLOAD matching s.ROLE.
func (s *STORE) EncodePayload(payload any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.encodePayload(payload)
}

// GetInfo returns a copy of the store's data, taken under the read lock.
func (s *STORE) GetInfo() STORE_INFO {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.STORE_INFO
}

func (s *STORE) AddNodes(node NODE) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	decoded, err := s.decodePayload()
	if err != nil {
		return err
	}
	payload, ok := decoded.(*MASTER_STORE_PAYLOAD)
	if !ok {
		return fmt.Errorf("store role %q cannot add nodes", s.ROLE)
	}

	payload.Nodes = append(payload.Nodes, node)

	if err := s.encodePayload(payload); err != nil {
		return err
	}

	if err := s.save(); err != nil {
		return err
	}
	pingChan := PingChannelType{
		NAME:      node.NAME,
		IP:        node.IP,
		PORT:      node.PORT,
		OPERATION: CREATE,
		ROLE:      "worker",
		ID:        node.ID,
	}

	pingChan.AddMessageInPingChannel(s.PINGING_CHANNEL)

	return nil
}

// SetNodeStatus sets a saved node's status and saves the store.
// On OFFLINE it stops the node's pinger, after unlocking so the ping loop can't block the store.
func (s *STORE) SetNodeStatus(id string, status STATUS) error {
	node, err := s.setNodeStatus(id, status)
	// node.ID is set once the status is in memory, even if the save failed.
	if status == OFFLINE && node.ID != "" {
		s.PINGING_CHANNEL <- PingChannelType{
			ID:        node.ID,
			IP:        node.IP,
			NAME:      node.NAME,
			PORT:      node.PORT,
			ROLE:      "worker",
			OPERATION: DELETE,
		}
	}
	return err
}

// setNodeStatus does SetNodeStatus's store write under the lock and returns the changed node.
func (s *STORE) setNodeStatus(id string, status STATUS) (NODE, error) {
	if !status.IsValid() {
		return NODE{}, fmt.Errorf("invalid node status %q", status)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	decoded, err := s.decodePayload()
	if err != nil {
		return NODE{}, err
	}
	payload, ok := decoded.(*MASTER_STORE_PAYLOAD)
	if !ok {
		return NODE{}, fmt.Errorf("store role %q cannot set node status", s.ROLE)
	}

	i := slices.IndexFunc(payload.Nodes, func(n NODE) bool { return n.ID == id })
	if i < 0 {
		return NODE{}, fmt.Errorf("%w: %q", ErrNodeNotFound, id)
	}
	payload.Nodes[i].Status = status

	if err := s.encodePayload(payload); err != nil {
		return NODE{}, err
	}
	return payload.Nodes[i], s.save()
}

// SetMasterStatus sets the worker's saved master status and saves the store.
func (s *STORE) SetMasterStatus(status STATUS) error {
	if !status.IsValid() {
		return fmt.Errorf("invalid master status %q", status)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	decoded, err := s.decodePayload()
	if err != nil {
		return err
	}
	payload, ok := decoded.(*NODE_STORE_PAYLOAD)
	if !ok {
		return fmt.Errorf("store role %q cannot set master status", s.ROLE)
	}
	if payload.MasterInfo.ID == "" {
		return errors.New("no saved master")
	}

	payload.MasterInfo.STATUS = status

	if err := s.encodePayload(payload); err != nil {
		return err
	}

	return s.save()
}

// ResetStatuses sets every saved status to UNKNOWN (used on restart, before reconcile).
func (s *STORE) ResetStatuses() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	decoded, err := s.decodePayload()
	if err != nil {
		return err
	}

	switch payload := decoded.(type) {
	case *MASTER_STORE_PAYLOAD:
		for i := range payload.Nodes {
			payload.Nodes[i].Status = UNKNOWN
		}
	case *NODE_STORE_PAYLOAD:
		// Never paired: no master status to reset.
		if payload.MasterInfo.ID == "" {
			return nil
		}
		payload.MasterInfo.STATUS = UNKNOWN
	}

	if err := s.encodePayload(decoded); err != nil {
		return err
	}

	return s.save()
}

// ErrNodeNotFound: no saved node has the given ID.
var ErrNodeNotFound = errors.New("node not found")

// UpdateNode replaces the saved node with the same ID and saves the store.
func (s *STORE) UpdateNode(node NODE) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	decoded, err := s.decodePayload()
	if err != nil {
		return err
	}
	payload, ok := decoded.(*MASTER_STORE_PAYLOAD)
	if !ok {
		return fmt.Errorf("store role %q cannot update nodes", s.ROLE)
	}

	for i := range payload.Nodes {
		if payload.Nodes[i].ID == node.ID {
			payload.Nodes[i] = node
			if err := s.encodePayload(payload); err != nil {
				return err
			}
			if err := s.save(); err != nil {
				return err
			}

			// The node may have a new IP/port; the ping loop moves its pinger.
			pingMsg := PingChannelType{
				ID:        node.ID,
				IP:        node.IP,
				NAME:      node.NAME,
				PORT:      node.PORT,
				ROLE:      "worker",
				OPERATION: UPDATE,
			}
			pingMsg.AddMessageInPingChannel(s.PINGING_CHANNEL)
			return nil
		}
	}

	return fmt.Errorf("%w: %q", ErrNodeNotFound, node.ID)
}

// ErrWorkerUpdate: the worker didn't accept a node update, so the master saved nothing.
var ErrWorkerUpdate = errors.New("worker did not accept the node update")

// EditNode applies edit to node id on a copy, sends the result to that worker (PUT /update),
// and saves on the master only if the worker answers 200. Returns the saved node.
func (s *STORE) EditNode(ctx context.Context, id string, edit func(node *NODE) error) (NODE, error) {
	// One edit at a time, so two CLI edits can't reach the worker and the master in different orders.
	s.editMu.Lock()
	defer s.editMu.Unlock()

	payload, err := s.MasterPayload()
	if err != nil {
		return NODE{}, err
	}
	i := slices.IndexFunc(payload.Nodes, func(n NODE) bool { return n.ID == id })
	if i < 0 {
		return NODE{}, fmt.Errorf("%w: %q", ErrNodeNotFound, id)
	}
	node := payload.Nodes[i]
	if err := edit(&node); err != nil {
		return NODE{}, err
	}
	update := node.UpdatePayload()

	// Worker first, without the store lock, so pings and reads don't wait on the network.
	if err := sendNodeUpdate(ctx, node.IP, node.PORT, update); err != nil {
		return NODE{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Re-read: a ping or the worker's PUT /node may have changed status/IP/port meanwhile.
	payload, err = payloadAs[MASTER_STORE_PAYLOAD](s)
	if err != nil {
		return NODE{}, err
	}
	i = slices.IndexFunc(payload.Nodes, func(n NODE) bool { return n.ID == id })
	if i < 0 {
		return NODE{}, fmt.Errorf("%w: %q", ErrNodeNotFound, id)
	}
	update.ApplyTo(&payload.Nodes[i])

	oldPayload := s.PAYLOAD
	if err := s.encodePayload(payload); err != nil {
		return NODE{}, err
	}
	if err := s.save(); err != nil {
		s.PAYLOAD = oldPayload // keep memory the same as disk
		return NODE{}, err
	}
	return payload.Nodes[i], nil
}

// sendNodeUpdate PUTs update to the worker's /update and waits up to 5 s for a 200.
func sendNodeUpdate(ctx context.Context, ip string, port int, update NODE_UPDATE) error {
	// Only name, Total* and metadata go to the worker.
	nodeInfoStr, err := json.Marshal(update)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	url := "http://" + net.JoinHostPort(ip, strconv.Itoa(port)) + "/update"
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(nodeInfoStr))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrWorkerUpdate, err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: worker answered %d", ErrWorkerUpdate, res.StatusCode)
	}
	return nil
}

// ApplyNodeUpdate saves the master's update onto this worker's own NODE (worker only) and returns it.
func (s *STORE) ApplyNodeUpdate(update NODE_UPDATE) (NODE, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	payload, err := payloadAs[NODE_STORE_PAYLOAD](s)
	if err != nil {
		return NODE{}, err
	}
	update.ApplyTo(&payload.Node)

	oldPayload, oldName := s.PAYLOAD, s.NAME
	if err := s.encodePayload(payload); err != nil {
		return NODE{}, err
	}
	// Keep the store's own name (used for mDNS) the same as the node's.
	s.NAME = payload.Node.NAME

	if err := s.save(); err != nil {
		s.PAYLOAD, s.NAME = oldPayload, oldName // keep memory the same as disk
		return NODE{}, err
	}
	return payload.Node, nil
}

func (s *STORE) AddPort(port int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.NETWORK_PORT = port

	err := s.save()
	if err != nil {
		return err
	}

	return nil
}

func (s *STORE) AddMasterInfoForWorker(masterInfo MASTER_NODE_INFO) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	decoded, err := s.decodePayload()
	if err != nil {
		return err
	}
	payload, ok := decoded.(*NODE_STORE_PAYLOAD)
	if !ok {
		return fmt.Errorf("store role %q cannot add master info", s.ROLE)
	}

	payload.MasterInfo = masterInfo

	if err := s.encodePayload(payload); err != nil {
		return err
	}

	if err := s.save(); err != nil {
		return err
	}

	pingChanStruct := PingChannelType{
		IP:        masterInfo.IP,
		ID:        masterInfo.ID,
		NAME:      masterInfo.NAME,
		PORT:      masterInfo.NETWORK_PORT,
		OPERATION: CREATE,
	}
	pingChanStruct.AddMessageInPingChannel(s.PINGING_CHANNEL)

	return nil
}

func (s *STORE) updateMasterPayloadWithoutLock(newPayload MASTER_STORE_PAYLOAD) error {
	newPayloadByte, err := json.Marshal(newPayload)

	if err != nil {
		return err
	}
	s.PAYLOAD = string(newPayloadByte)
	return s.save()

}

// MasterDeleteWorkerNode asks the worker to delete itself, then removes the node from the master.
// The bool is true if the worker confirmed. The node is removed even if the worker didn't answer.
func (s *STORE) MasterDeleteWorkerNode(id string) (bool, error) {
	node, err := s.masterNode(id)
	if err != nil {
		return false, err
	}

	// The worker call can take 5 s, so it runs without the store lock.
	flag, _ := node.Delete()

	if err := s.removeNode(id); err != nil {
		return false, err
	}

	// Sent after unlocking, so a busy ping loop can't block the store.
	s.PINGING_CHANNEL <- PingChannelType{
		ID:        id,
		NAME:      node.NAME,
		IP:        node.IP,
		PORT:      node.PORT,
		ROLE:      "worker",
		OPERATION: DELETE,
	}

	return flag, nil
}

// removeNode drops node id from a fresh read of the payload and saves, so changes made meanwhile are kept.
func (s *STORE) removeNode(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	payload, err := payloadAs[MASTER_STORE_PAYLOAD](s)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(payload.Nodes, func(n NODE) bool { return n.ID == id })
	if i < 0 {
		return ErrNodeNotFound // removed by another call meanwhile
	}
	payload.Nodes = slices.Delete(payload.Nodes, i, i+1)
	return s.updateMasterPayloadWithoutLock(payload)
}

// MasterKillWorkerNode stops the worker's daemon, then marks it OFFLINE (which also stops its pinger).
func (s *STORE) MasterKillWorkerNode(id string) error {
	node, err := s.masterNode(id)
	if err != nil {
		return err
	}

	// The worker call can take 5 s, so it runs without the store lock.
	if err := node.MasterKill(); err != nil {
		return err
	}

	return s.SetNodeStatus(id, OFFLINE)
}

// masterNode returns a copy of saved node id, or ErrNodeNotFound.
func (s *STORE) masterNode(id string) (NODE, error) {
	payload, err := s.MasterPayload()
	if err != nil {
		return NODE{}, err
	}
	i := slices.IndexFunc(payload.Nodes, func(n NODE) bool { return n.ID == id })
	if i < 0 {
		return NODE{}, ErrNodeNotFound
	}
	return payload.Nodes[i], nil
}
