package utils

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	system_error "github.com/raiashpanda007/orbit/internal/error"
	"github.com/raiashpanda007/orbit/internal/types"
)

type deviceMap struct {
	status bool
	info   types.PingChannelType
}

func httpPingCall(rootCtx context.Context, client *http.Client, inputMsg *deviceMap, outMsgChan chan types.OutputPingChannel, sysErr *system_error.SystemError, url string, failedFlag *bool) {
	childCtx, cancel := context.WithTimeout(rootCtx, 2*time.Second)

	req, err := http.NewRequestWithContext(childCtx, http.MethodGet, url, nil)

	if err != nil {
		sysErr.NewError(rootCtx, "UNABLE TO FORM REQUEST ", 2, err)
		outMsgChan <- types.OutputPingChannel{
			ID:   inputMsg.info.ID,
			IP:   inputMsg.info.IP,
			PORT: inputMsg.info.PORT,
			NAME: inputMsg.info.NAME,
		}
		return
	}

	res, err := client.Do(req)
	if err != nil || res.StatusCode != 200 {
		sysErr.NewError(rootCtx, "UNABLE TO CONNECT TO THE DEV :: "+inputMsg.info.ID, 2, err) // TODO: to add retry and status logic

		if *failedFlag {
			outMsgChan <- types.OutputPingChannel{
				ID:     inputMsg.info.ID,
				IP:     inputMsg.info.IP,
				NAME:   inputMsg.info.NAME,
				PORT:   inputMsg.info.PORT,
				STATUS: false,
			}
		}
		*failedFlag = true

	}

	defer cancel()

}

func loopHttpPingCall(rootCtx context.Context, device *deviceMap, endpoint string, outMsgChan chan types.OutputPingChannel, sysErr *system_error.SystemError) {
	completeEndPoint := "http://" + net.JoinHostPort(device.info.IP, strconv.Itoa(device.info.PORT)) + "/" + endpoint
	client := &http.Client{Timeout: 2 * time.Second}
	ticker := time.NewTicker(time.Duration(5 * time.Second))
	failedFlag := false
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			httpPingCall(rootCtx, client, device, outMsgChan, sysErr, completeEndPoint, &failedFlag)

		case <-rootCtx.Done():
			return
		}
	}

}

// TODO: we have to update that the
func ProcessPingMessages(role string, rootCtx context.Context, log *slog.Logger, sysErr *system_error.SystemError, inputChn chan types.PingChannelType, endpoint string, outputChn chan types.OutputPingChannel) {
	log.Info("HEALTH CHECK STARTING FOR :: ", role)

	var devMap map[string]*deviceMap
	devMap = make(map[string]*deviceMap)
	for {

		select {
		case msg := <-inputChn:
			if msg.PORT <= 0 || msg.IP == "" {
				sysErr.NewError(rootCtx, "PING ROUTINE CAN'T GET IP AND PORT", 2, errors.New("CAN'T READ IP AND PORT"))
				continue
			}
			if msg.OPERATION != types.OPS("delete") {
				devMap[msg.ID] = &deviceMap{
					status: true,
					info:   msg,
				}
			}
			for _, dev := range devMap {
				go loopHttpPingCall(rootCtx, dev, endpoint, outputChn, sysErr)
			}

		case <-rootCtx.Done():
			log.Info("DAEMON PROCESS KILLED KILLING Ping ROUTINE")
			return

		}

	}
}
