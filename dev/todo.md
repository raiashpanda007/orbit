## Add  channel and routine that will keep pinging workers ... 

- [ ] **FIRST, before any other daemon work: retry logic rework (do all of these together)**:
  - `httpPingCall`: reset `failedFlag` on a successful ping;
  - `httpPingCall`: send only when the status changes, including recovery (`STATUS: true`);
  - `httpPingCall`: the request-build error path sends without setting `STATUS` and skips the `failedFlag` check; make it follow the same rule;
  - `httpPingCall`: `res.Body.Close()`;
  - `httpPingCall`: `defer cancel()` right after `context.WithTimeout` (go vet warning);
  - `ProcessOutputMsgChan`: log the errors `SetNodeStatus` / `SetMasterStatus` return (node not found, no saved master);
- [ ] **Handle DELETE in `ProcessPingMessages`** (`internal/utils/ping.go`): stop the device's pinger and remove it from `devMap`. The store needs a remove-node helper that sends `DELETE`.
- [x] **Consume the ping output channel**: `ProcessOutputMsgChan` reads `outMsgChan` and calls `SetNodeStatus` (master) / `SetMasterStatus` (worker). Started on first start and restart.
- [ ] **"Find devices" command**: re-run mDNS discovery on demand. A master restart skips discovery, so a worker that moved while both were down is only found again this way.



## SOLUTION:
For retrying logic:

    Plan is pretty simple ..
    --- 1st commit ---
    (Support status enum)
    -- 2nd commit ---
    1. ping false .. and that make the status enum...
    2. then make failedFalse .... will make the node ... or any service .. CAN'T CONNECT
    3. then failedFalse is true ... then make the node.status == OFFLINE
    --- 3rd commit ---
    add logic .. remove nodes .. too .. 
    4. Keep retrying .. (until user removes that node).
    5. Until users asks it delete a node we won't remove  the node (later on part first complete cli part)



