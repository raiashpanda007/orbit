package worker_master_com

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

// sendNode sends the worker's NODE to the master and returns the HTTP status.
func sendNode(ctx context.Context, client *http.Client, method, endpoint string, body []byte) (int, error) {
	childCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(childCtx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()

	var masterResp types.RESPONSE
	if err := json.NewDecoder(res.Body).Decode(&masterResp); err != nil {
		return res.StatusCode, err
	}
	if !masterResp.Success {
		return res.StatusCode, fmt.Errorf("master replied: %s", masterResp.Message)
	}
	return res.StatusCode, nil
}

// RetryWithMaster sends this worker's latest NODE to the saved master (PUT /node).
// If the master no longer has it (404), it adds it again (POST /node).
func RetryWithMaster(rootCtx context.Context, log *slog.Logger, sysErr system_error.SystemError, store *types.STORE, client *http.Client, pingInputMsgChan chan types.PingChannelType) {
	if store.GetInfo().ROLE != "worker" {
		sysErr.NewError(rootCtx, "MASTER CAN'T RETRY ON  IT SELF", 3, errors.New("MASTER CAN'T RETRY ON  IT SELF"))
		return
	}

	decoded, err := store.DecodePayload()
	if err != nil {
		sysErr.NewError(rootCtx, "INVALID JSON SAVED", 3, err)
		return
	}
	payload, ok := decoded.(*types.NODE_STORE_PAYLOAD)
	if !ok {
		sysErr.NewError(rootCtx, "INVALID JSON SAVED", 3, fmt.Errorf("store payload is %T, not a worker payload", decoded))
		return
	}

	masterInfo := payload.MasterInfo
	// Never paired: nothing to retry, mDNS discovery handles it.
	if masterInfo.ID == "" {
		log.Info("NO SAVED MASTER, WAITING FOR DISCOVERY")
		return
	}

	// Ping the saved master even if this reconcile fails, so we notice when it comes back.
	pingInputMsgChan <- types.PingChannelType{
		ID:        masterInfo.ID,
		IP:        masterInfo.IP,
		NAME:      masterInfo.NAME,
		ROLE:      "master",
		PORT:      masterInfo.NETWORK_PORT,
		OPERATION: types.CREATE,
	}

	// The running server's port is the truth; Node.PORT may still hold the old one.
	node := payload.Node
	node.PORT = store.GetInfo().NETWORK_PORT

	body, err := json.Marshal(node)
	if err != nil {
		sysErr.NewError(rootCtx, "UNABLE TO ENCODE NODE FOR MASTER", system_error.ErrInvalidData, err)
		return
	}

	masterInfoEndpoint := "http://" + net.JoinHostPort(masterInfo.IP, strconv.Itoa(masterInfo.NETWORK_PORT)) + "/node"

	status, err := sendNode(rootCtx, client, http.MethodPut, masterInfoEndpoint, body)
	if status == http.StatusNotFound {
		// Master lost this node, so add it again.
		status, err = sendNode(rootCtx, client, http.MethodPost, masterInfoEndpoint, body)
		if err == nil && status != http.StatusCreated {
			err = fmt.Errorf("unexpected status %d", status)
		}
	} else if err == nil && status != http.StatusOK {
		err = fmt.Errorf("unexpected status %d", status)
	}

	// One failed contact is NO_RESP; the pinger decides OFFLINE.
	masterStatus := types.NO_RESPONSE
	if err == nil {
		masterStatus = types.ONLINE
	}
	if statusErr := store.SetMasterStatus(masterStatus); statusErr != nil {
		sysErr.NewError(rootCtx, "UNABLE TO SAVE MASTER STATUS", system_error.ErrInvalidData, statusErr)
	}

	if err != nil {
		sysErr.NewError(rootCtx, "MASTER DID NOT ANSWER", system_error.ErrNoResponse, err)
		return
	}

	log.Info("MASTER RECONCILED", "masterId", masterInfo.ID, "ip", masterInfo.IP, "port", masterInfo.NETWORK_PORT, "nodePort", node.PORT)
}
