//go:build e2e

package e2e

import (
	"strings"
	"testing"
	"time"
)

// waitFor keeps checking until it's true, or fails the test.
func waitFor(t *testing.T, what string, timeout time.Duration, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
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
