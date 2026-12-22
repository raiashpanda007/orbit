package master_worker_com

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/raiashpanda007/orbit/internal/daemon"
	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

type ErrorChan struct {
	Err    error
	Node   types.NODE
	Status bool
}

func reconcileNode(daemonState *daemon.Daemon, node types.NODE, client *http.Client, body []byte, errorChn chan ErrorChan, inputMsgChan chan types.PingChannelType) {

	workerInfoEndpoint := "http://" + net.JoinHostPort(node.IP, strconv.Itoa(node.PORT)) + "/node"

	childCtx, cancel := context.WithTimeout(daemonState.RootCtx, 10*time.Second)

	defer cancel()

	req, err := http.NewRequestWithContext(childCtx, http.MethodPost, workerInfoEndpoint, bytes.NewReader(body))

	if err != nil {
		errChanStruct := ErrorChan{
			Err:    err,
			Node:   node,
			Status: false,
		}
		errorChn <- errChanStruct
		return
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := client.Do(req)

	if err != nil {
		errChanStruct := ErrorChan{
			Err:    err,
			Node:   node,
			Status: false,
		}
		errorChn <- errChanStruct
		return
	}
	defer res.Body.Close()
	var workerResp types.RESPONSE

	err = json.NewDecoder(res.Body).Decode(&workerResp)

	if err != nil {
		errChanStruct := ErrorChan{
			Err:    err,
			Node:   node,
			Status: false,
		}
		errorChn <- errChanStruct
		return
	}

	errChanStruct := ErrorChan{
		Err:    nil,
		Node:   node,
		Status: res.StatusCode == http.StatusCreated && workerResp.Success,
	}
	errorChn <- errChanStruct

	pingInputStruct := types.PingChannelType{
		ID:        node.ID,
		IP:        node.IP,
		NAME:      node.NAME,
		ROLE:      "worker",
		PORT:      node.PORT,
		OPERATION: types.CREATE,
	}
	inputMsgChan <- pingInputStruct
}

func RetryWithWorkers(daemonState *daemon.Daemon, inputPingChan chan types.PingChannelType) {
	if daemonState.Store.GetInfo().ROLE != "master" {
		daemonState.SysErr.NewError(daemonState.RootCtx, "WORKER CAN'T RETRY ON OTHER WORKERS ONLY CAN CONNECT TO MASTER", 3, errors.New("WORKER CAN'T RETRY ON OTHER WORKERS ONLY CAN CONNECT TO MASTER"))
		return
	}

	// GET each nodes from the store ... then spin up on routine ..// for each connection ...r
	var masterNode types.MASTER_STORE_PAYLOAD

	err := json.Unmarshal([]byte(daemonState.Store.GetInfo().PAYLOAD), &masterNode)

	if err != nil {
		daemonState.SysErr.NewError(daemonState.RootCtx, "Unable to jsonify saved data ", 3, err)
		return
	}

	if len(masterNode.Nodes) == 0 {
		return
	}

	// Send the master's current details so workers save its latest port.
	info := daemonState.Store.GetInfo()
	masterInfo := types.MASTER_NODE_INFO{
		ID:           info.ID,
		NAME:         info.NAME,
		IP:           info.IP,
		NETWORK_PORT: info.NETWORK_PORT,
	}
	body, err := json.Marshal(masterInfo)
	if err != nil {
		daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO ENCODE MASTER INFO FOR WORKERS", system_error.ErrInvalidData, err)
		return
	}

	client := &http.Client{Timeout: 10 * time.Second}
	errorChan := make(chan ErrorChan, len(masterNode.Nodes))
	for _, node := range masterNode.Nodes {
		go reconcileNode(daemonState, node, client, body, errorChan, inputPingChan)
	}

	// Wait for every node, not just the first.
	for range masterNode.Nodes {
		select {
		case <-daemonState.RootCtx.Done():
			return
		case result := <-errorChan:
			// One failed contact is NO_RESP; the pinger decides OFFLINE.
			status := types.NO_RESPONSE
			if result.Err == nil && result.Status {
				status = types.ONLINE
			}
			if err := daemonState.Store.SetNodeStatus(result.Node.ID, status); err != nil {
				daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO SAVE NODE STATUS", system_error.ErrInvalidData, err)
			}

			daemonState.Log.Info("NODE RECONCILED", "id", result.Node.ID, "ip", result.Node.IP, "port", result.Node.PORT, "status", status, "err", result.Err)
		}
	}
}
