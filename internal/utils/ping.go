package utils

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/raiashpanda007/orbit/internal/daemon"
	"github.com/raiashpanda007/orbit/internal/types"
)

type deviceMap struct {
	mu          sync.Mutex // guards info: ProcessPingMessages writes it, the pinger reads it
	status      bool
	routineChan chan bool
	info        types.PingChannelType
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
func httpPingCall(daemonState *daemon.Daemon, client *http.Client, inputMsg *deviceMap, outMsgChan chan types.OutputPingChannel, url string, failedCount *int) {
	info := inputMsg.getInfo()
	childCtx, cancel := context.WithTimeout(daemonState.RootCtx, 2*time.Second)

	req, err := http.NewRequestWithContext(childCtx, http.MethodGet, url, nil)

	if err != nil {
		daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO FORM REQUEST ", 2, err)
		outMsgChan <- types.OutputPingChannel{
			ID:   info.ID,
			IP:   info.IP,
			PORT: info.PORT,
			NAME: info.NAME,
		}
		defer cancel()
		return
	}

	res, err := client.Do(req)
	if err != nil || res.StatusCode != 200 {
		daemonState.SysErr.NewError(daemonState.RootCtx, "UNABLE TO CONNECT TO THE DEV :: "+info.ID, 2, err)

		if *failedCount == 3 {
			outMsgChan <- types.OutputPingChannel{
				ID:     info.ID,
				IP:     info.IP,
				NAME:   info.NAME,
				PORT:   info.PORT,
				STATUS: types.OFFLINE,
			}
		}
		if *failedCount < 3 {
			outMsgChan <- types.OutputPingChannel{
				ID:     info.ID,
				IP:     info.IP,
				NAME:   info.NAME,
				PORT:   info.PORT,
				STATUS: types.NO_RESPONSE,
			}
		}
		*failedCount++

	} else {
		if *failedCount != 0 {
			outMsgChan <- types.OutputPingChannel{
				ID:     info.ID,
				IP:     info.IP,
				NAME:   info.NAME,
				PORT:   info.PORT,
				STATUS: types.ONLINE,
			}
		}
		*failedCount = 0

		daemonState.Log.Info("PING OK", "role", info.ROLE, "id", info.ID, "name", info.NAME, "ip", info.IP, "port", info.PORT, "status", res.StatusCode)
	}

	defer cancel()

}

func loopHttpPingCall(daemonState *daemon.Daemon, device *deviceMap, endpoint string, outMsgChan chan types.OutputPingChannel) {
	client := &http.Client{Timeout: 2 * time.Second}
	ticker := time.NewTicker(time.Duration(5 * time.Second))
	failedCount := 0
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			// Built every tick, so an UPDATE's new address is used on the next ping.
			info := device.getInfo()
			completeEndPoint := "http://" + net.JoinHostPort(info.IP, strconv.Itoa(info.PORT)) + "/" + endpoint
			httpPingCall(daemonState, client, device, outMsgChan, completeEndPoint, &failedCount)

		case <-daemonState.RootCtx.Done():
			return

		case <-device.routineChan:
			return
		}

	}

}

// TODO: a worker that fails the master-restart reconcile is never sent here (no pinger).
// Mark it OFFLINE there instead of NO_RESP (RetryWithWorkers, master/workers/reconcile.go).
func ProcessPingMessages(daemonState *daemon.Daemon, inputChn chan types.PingChannelType, endpoint string, outputChn chan types.OutputPingChannel) {
	daemonState.Log.Info("HEALTH CHECK STARTING", "role", daemonState.Role)

	var devMap map[string]*deviceMap
	devMap = make(map[string]*deviceMap)
	for {

		select {
		case msg := <-inputChn:
			if msg.OPERATION == types.DELETE {
				daemonState.Log.Info("PING", "ID:: ", msg.ID, "DELETED")
				dev, ok := devMap[msg.ID]
				if !ok {
					continue // unknown id: nothing to remove
				}
				// close, not send: a send waits for the pinger, which may be stuck on a full output channel.
				close(dev.routineChan)
				delete(devMap, msg.ID)
				daemonState.Log.Info("PING STOPPED", "id", msg.ID)
				continue

			}
			if msg.PORT <= 0 || msg.IP == "" {
				daemonState.SysErr.NewError(daemonState.RootCtx, "PING ROUTINE CAN'T GET IP AND PORT", 2, errors.New("CAN'T READ IP AND PORT"))
				continue
			}

			// CREATE or UPDATE for a known ID: keep its one pinger, just change the address.
			if old, ok := devMap[msg.ID]; ok {
				oldInfo := old.getInfo()
				if oldInfo.IP == msg.IP && oldInfo.PORT == msg.PORT {
					daemonState.Log.Info("PING UNCHANGED", "role", msg.ROLE, "id", msg.ID, "ip", msg.IP, "port", msg.PORT)
					continue
				}
				old.setInfo(msg)
				daemonState.Log.Info("PING UPDATED", "role", msg.ROLE, "id", msg.ID, "oldIp", oldInfo.IP, "oldPort", oldInfo.PORT, "ip", msg.IP, "port", msg.PORT)
				continue
			}

			// New ID: start one pinger for this device only.
			dev := &deviceMap{
				status:      true,
				info:        msg,
				routineChan: make(chan bool),
			}
			devMap[msg.ID] = dev
			go loopHttpPingCall(daemonState, dev, endpoint, outputChn)
			daemonState.Log.Info("PING STARTED", "role", msg.ROLE, "id", msg.ID, "ip", msg.IP, "port", msg.PORT)

		case <-daemonState.RootCtx.Done():
			daemonState.Log.Info("DAEMON PROCESS KILLED KILLING Ping ROUTINE")
			return
		}

	}
}
func ProcessOutputMsgChan(daemonState *daemon.Daemon, outputChn chan types.OutputPingChannel) {
	daemonState.Log.Info("PING OUTPUT CHECK STARTING", "role", daemonState.Role)
	for {
		select {
		case <-daemonState.RootCtx.Done():
			daemonState.Log.Warn("ROOT CTX KILLED OUTPUT PING CHAN")
			return
		case msg := <-outputChn:
			if daemonState.Role == "master" {
				if err := daemonState.Store.SetNodeStatus(msg.ID, msg.STATUS); err != nil {
					daemonState.Log.Warn("PING STATUS NOT SAVED", "id", msg.ID, "status", msg.STATUS, "err", err)
				}
			}
			if daemonState.Role == "worker" {
				if err := daemonState.Store.SetMasterStatus(msg.STATUS); err != nil {
					daemonState.Log.Warn("PING STATUS NOT SAVED", "id", msg.ID, "status", msg.STATUS, "err", err)
				}
			}
		}

	}
}
