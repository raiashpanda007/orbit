package master_worker_com

import (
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

type reconcileWorkerResponse struct {
	STATUS bool
}

func reconcileNode(ctx context.Context, log *slog.Logger, node types.NODE, errorChn chan ErrorChan) {

	workerInfoEndpoint := "http://" + net.JoinHostPort(node.IP, strconv.Itoa(node.PORT)) + "/node"

	childCtx, cancel := context.WithTimeout(ctx, 10*time.Second)

	defer cancel()

	req, err := http.NewRequestWithContext(childCtx, http.MethodGet, workerInfoEndpoint, nil)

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

	var client *http.Client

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
	var workerResp reconcileWorkerResponse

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

	//TODO: add mechanism to update the store
	errChanStruct := ErrorChan{
		Err:    nil,
		Node:   node,
		Status: workerResp.STATUS,
	}
	errorChn <- errChanStruct
}

func RetryWithWorkers(rootCtx context.Context, log *slog.Logger, sysError system_error.SystemError, store *types.STORE) {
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

	errorChan := make(chan ErrorChan, 10) // idk what number to err channel
	for _, node := range masterNode.Nodes {
		go reconcileNode(rootCtx, log, node, errorChan)
	}

	select {

	case <-rootCtx.Done():
		return
	case <-errorChan:
		return // Temp testing

	}

}
