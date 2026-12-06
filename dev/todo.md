## Add  channel and routine that will keep pinging workers ... 

- [ ] **Handle DELETE in `ProcessPingMessages`** (`internal/utils/ping.go`): stop the device's pinger and remove it from `devMap`. The store needs a remove-node helper that sends `DELETE`.
- [ ] **Consume the ping output channel**: read `outMsgChan` and call `SetNodeStatus` (master) / `SetMasterStatus` (worker).
- [ ] **`httpPingCall` fixes**:
  - reset `failedFlag` on a successful ping;
  - send only when the status changes, including recovery (`STATUS: true`);
  - `res.Body.Close()`;
  - `defer cancel()` right after `context.WithTimeout` (go vet warning).
- [ ] **"Find devices" command**: re-run mDNS discovery on demand. A master restart skips discovery, so a worker that moved while both were down is only found again this way.
