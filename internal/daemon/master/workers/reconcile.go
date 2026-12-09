package master_worker_com

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

type ErrorChan struct {
	Err    error
	Node   types.NODE
	Status bool
}

func reconcileNode(ctx context.Context, log *slog.Logger, node types.NODE, client *http.Client, body []byte, errorChn chan ErrorChan, inputMsgChan chan types.PingChannelType) {

	workerInfoEndpoint := "http://" + net.JoinHostPort(node.IP, strconv.Itoa(node.PORT)) + "/node"

	childCtx, cancel := context.WithTimeout(ctx, 10*time.Second)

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

func RetryWithWorkers(rootCtx context.Context, log *slog.Logger, sysError system_error.SystemError, store *types.STORE, inputPingChan chan types.PingChannelType) {
	if store.GetInfo().ROLE != "master" {
		sysError.NewError(rootCtx, "WORKER CAN'T RETRY ON OTHER WORKERS ONLY CAN CONNECT TO MASTER", 3, errors.New("WORKER CAN'T RETRY ON OTHER WORKERS ONLY CAN CONNECT TO MASTER"))
		return
	}

	// GET each nodes from the store ... then spin up on routine ..// for each connection ...r
	var masterNode types.MASTER_STORE_PAYLOAD

	err := json.Unmarshal([]byte(store.GetInfo().PAYLOAD), &masterNode)

	if err != nil {
		sysError.NewError(rootCtx, "Unable to jsonify saved data ", 3, err)
		return
	}

	if len(masterNode.Nodes) == 0 {
		return
	}

	// Send the master's current details so workers save its latest port.
	info := store.GetInfo()
	masterInfo := types.MASTER_NODE_INFO{
		ID:           info.ID,
		NAME:         info.NAME,
		IP:           info.IP,
		NETWORK_PORT: info.NETWORK_PORT,
	}
	body, err := json.Marshal(masterInfo)
	if err != nil {
		sysError.NewError(rootCtx, "UNABLE TO ENCODE MASTER INFO FOR WORKERS", system_error.ErrInvalidData, err)
		return
	}

	client := &http.Client{Timeout: 10 * time.Second}
	errorChan := make(chan ErrorChan, len(masterNode.Nodes))
	for _, node := range masterNode.Nodes {
		go reconcileNode(rootCtx, log, node, client, body, errorChan, inputPingChan)
	}

	// Wait for every node, not just the first.
	for range masterNode.Nodes {
		select {
		case <-rootCtx.Done():
			return
		case result := <-errorChan:
			// One failed contact is NO_RESP; the pinger decides OFFLINE.
			status := types.NO_RESPONSE
			if result.Err == nil && result.Status {
				status = types.ONLINE
			}
			if err := store.SetNodeStatus(result.Node.ID, status); err != nil {
				sysError.NewError(rootCtx, "UNABLE TO SAVE NODE STATUS", system_error.ErrInvalidData, err)
			}

			log.Info("NODE RECONCILED", "id", result.Node.ID, "ip", result.Node.IP, "port", result.Node.PORT, "status", status, "err", result.Err)
		}
	}
}
