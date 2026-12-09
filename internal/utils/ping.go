package utils

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

type deviceMap struct {
	mu     sync.Mutex // guards info: ProcessPingMessages writes it, the pinger reads it
	status bool
	info   types.PingChannelType
}

func (d *deviceMap) getInfo() types.PingChannelType {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.info
}

func (d *deviceMap) setInfo(info types.PingChannelType) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.info = info
}

/*
	Plan is pretty simple ..
	1. ping false .. and that make the status ...
	2. then make failedFalse .... will make the node ... or any service .. CAN'T CONNECT
	3. then failedFalse is true ... then make the node.status == OFFLINE
	4. Keep retrying .. (until user removes that node).
	5. Until users asks it delete a node we won't remove  the node (later on part first complete cli part)

*/

func httpPingCall(rootCtx context.Context, log *slog.Logger, client *http.Client, inputMsg *deviceMap, outMsgChan chan types.OutputPingChannel, sysErr *system_error.SystemError, url string, failedFlag *bool) {
	info := inputMsg.getInfo()
	childCtx, cancel := context.WithTimeout(rootCtx, 2*time.Second)

	req, err := http.NewRequestWithContext(childCtx, http.MethodGet, url, nil)

	if err != nil {
		sysErr.NewError(rootCtx, "UNABLE TO FORM REQUEST ", 2, err)
		outMsgChan <- types.OutputPingChannel{
			ID:   info.ID,
			IP:   info.IP,
			PORT: info.PORT,
			NAME: info.NAME,
		}
		return
	}

	res, err := client.Do(req)
	if err != nil || res.StatusCode != 200 {
		sysErr.NewError(rootCtx, "UNABLE TO CONNECT TO THE DEV :: "+info.ID, 2, err)

		if *failedFlag {
			outMsgChan <- types.OutputPingChannel{
				ID:     info.ID,
				IP:     info.IP,
				NAME:   info.NAME,
				PORT:   info.PORT,
				STATUS: types.OFFLINE,
			}
		}
		*failedFlag = true

	} else {
		log.Info("PING OK", "role", info.ROLE, "id", info.ID, "name", info.NAME, "ip", info.IP, "port", info.PORT, "status", res.StatusCode)
	}

	defer cancel()

}

func loopHttpPingCall(rootCtx context.Context, log *slog.Logger, device *deviceMap, endpoint string, outMsgChan chan types.OutputPingChannel, sysErr *system_error.SystemError) {
	client := &http.Client{Timeout: 2 * time.Second}
	ticker := time.NewTicker(time.Duration(5 * time.Second))
	failedFlag := false
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			// Built every tick, so an UPDATE's new address is used on the next ping.
			info := device.getInfo()
			completeEndPoint := "http://" + net.JoinHostPort(info.IP, strconv.Itoa(info.PORT)) + "/" + endpoint
			httpPingCall(rootCtx, log, client, device, outMsgChan, sysErr, completeEndPoint, &failedFlag)

		case <-rootCtx.Done():
			return
		}
	}

}

func ProcessPingMessages(role string, rootCtx context.Context, log *slog.Logger, sysErr *system_error.SystemError, inputChn chan types.PingChannelType, endpoint string, outputChn chan types.OutputPingChannel) {
	log.Info("HEALTH CHECK STARTING", "role", role)

	// TODO: consume outputChn: SetNodeStatus (master) / SetMasterStatus (worker).
	var devMap map[string]*deviceMap
	devMap = make(map[string]*deviceMap)
	for {

		select {
		case msg := <-inputChn:
			// TODO: handle DELETE: stop the device's pinger and remove it from devMap.
			if msg.OPERATION == types.DELETE {
				log.Warn("PING DELETE NOT HANDLED YET", "id", msg.ID)
				continue
			}
			if msg.PORT <= 0 || msg.IP == "" {
				sysErr.NewError(rootCtx, "PING ROUTINE CAN'T GET IP AND PORT", 2, errors.New("CAN'T READ IP AND PORT"))
				continue
			}

			// CREATE or UPDATE for a known ID: keep its one pinger, just change the address.
			if old, ok := devMap[msg.ID]; ok {
				oldInfo := old.getInfo()
				if oldInfo.IP == msg.IP && oldInfo.PORT == msg.PORT {
					log.Info("PING UNCHANGED", "role", msg.ROLE, "id", msg.ID, "ip", msg.IP, "port", msg.PORT)
					continue
				}
				old.setInfo(msg)
				log.Info("PING UPDATED", "role", msg.ROLE, "id", msg.ID, "oldIp", oldInfo.IP, "oldPort", oldInfo.PORT, "ip", msg.IP, "port", msg.PORT)
				continue
			}

			// New ID: start one pinger for this device only.
			dev := &deviceMap{
				status: true,
				info:   msg,
			}
			devMap[msg.ID] = dev
			go loopHttpPingCall(rootCtx, log, dev, endpoint, outputChn, sysErr)
			log.Info("PING STARTED", "role", msg.ROLE, "id", msg.ID, "ip", msg.IP, "port", msg.PORT)

		case <-rootCtx.Done():
			log.Info("DAEMON PROCESS KILLED KILLING Ping ROUTINE")
			return
		}

	}
}
func ProcessOutputMsgChan(role string, rootCtx context.Context, log *slog.Logger, sysErrr *system_error.SystemError, outputChn chan types.OutputPingChannel, store *types.STORE) {
	log.Info("PING OUTPUT CHECK STARTING", "role", role)
	for {
		select {
		case <-rootCtx.Done():
			log.Warn("ROOT CTX KILLED OUTPUT PING CHAN")
			return
		case msg := <-outputChn:
			if role == "master" {
				store.SetNodeStatus(msg.ID, msg.STATUS)
			}
			if role == "worker" {
				store.SetMasterStatus(msg.STATUS)
			}
		}

	}
}
