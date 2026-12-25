//go:build e2e

package e2e

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// waitFor keeps checking until it's true, or fails the test.
func waitFor(t *testing.T, what string, timeout time.Duration, check func() bool) {
	t.Helper()
	t.Logf("waiting for %s", what)
	start := time.Now()
	deadline := start.Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			t.Logf("done: %s (took %.1fs)", what, time.Since(start).Seconds())
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// onlineWorkers counts the ONLINE workers the master knows.
func onlineWorkers(t *testing.T) int {
	t.Helper()
	return strings.Count(docker(t, "exec", "orbit-master", "orbit", "nodes", "list"), "ONLINE")
}

// workerID reads a worker's node ID from the worker.json in its container.
func workerID(t *testing.T, container string) string {
	t.Helper()
	var saved struct {
		ID string `json:"id"`
	}
	out := docker(t, "exec", container, "cat", "/root/.orbit/worker.json")
	if err := json.Unmarshal([]byte(out), &saved); err != nil || saved.ID == "" {
		t.Fatalf("no worker id in %s: %v\n%s", container, err, out)
	}
	return saved.ID
}

// nodeListed says if the master still has the node with this ID.
func nodeListed(t *testing.T, id string) bool {
	t.Helper()
	return strings.Contains(docker(t, "exec", "orbit-master", "orbit", "nodes", "list", "-o", "json"), id)
}
