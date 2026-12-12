package types

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
	PINGING_CHANNEL chan PingChannelType
	WRITE_CHANNEL   chan DiskWrite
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

	if s.WRITE_CHANNEL == nil {
		return fmt.Errorf("store write channel is not set")
	}

	done := make(chan error, 1)
	s.WRITE_CHANNEL <- DiskWrite{
		Path: path,
		Data: storeByte,
		Done: done,
	}
	return <-done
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

// DecodePayload returns PAYLOAD as MASTER_STORE_PAYLOAD (master) or NODE_STORE_PAYLOAD (worker).
func (s *STORE) DecodePayload() (any, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.decodePayload()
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
func (s *STORE) SetNodeStatus(id string, status STATUS) error {
	if !status.IsValid() {
		return fmt.Errorf("invalid node status %q", status)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	decoded, err := s.decodePayload()
	if err != nil {
		return err
	}
	payload, ok := decoded.(*MASTER_STORE_PAYLOAD)
	if !ok {
		return fmt.Errorf("store role %q cannot set node status", s.ROLE)
	}

	var foundedNode *NODE
	found := false
	for i := range payload.Nodes {
		foundedNode = &payload.Nodes[i]
		if payload.Nodes[i].ID == id {
			payload.Nodes[i].Status = status
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("node %q not found", id)
	}

	if err := s.encodePayload(payload); err != nil {
		return err
	}
	if status == OFFLINE {
		s.PINGING_CHANNEL <- PingChannelType{
			ID:        foundedNode.ID,
			IP:        foundedNode.IP,
			NAME:      foundedNode.NAME,
			ROLE:      "worker",
			OPERATION: DELETE,
		}
	}

	return s.save()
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
