//go:build e2e

package e2e

import (
	"strings"
	"testing"
	"time"
)

func TestDeleteOneWorker(t *testing.T) {
	// 1. Start 1 master and 3 workers.
	startContainer(t)

	waitFor(t, "startup discovery to end", 30*time.Second, func() bool {
		return strings.Contains(docker(t, "logs", "orbit-master"), "DISCOVERY ENDED")
	})
	if got := onlineWorkers(t); got != 3 {
		t.Fatalf("at start: got %d workers, want 3", got)
	}

	// 2. Delete the first worker's node.
	id := workerID(t, "e2e-worker-1")
	out := docker(t, "exec", "orbit-master", "orbit", "nodes", "delete", id, "--yes")
	if !strings.Contains(out, "deleted") {
		t.Errorf("delete output:\n%s", out)
	}

	// 3. The master forgot it and still knows the other 2.
	if nodeListed(t, id) {
		t.Errorf("node %s is still on the master", id)
	}
	if got := onlineWorkers(t); got != 2 {
		t.Errorf("after delete: got %d workers, want 2", got)
	}

	// 4. The worker stopped by itself, and the master stopped pinging it.
	waitFor(t, "the worker to stop", 10*time.Second, func() bool {
		return strings.TrimSpace(docker(t, "inspect", "-f", "{{.State.Status}}", "e2e-worker-1")) == "exited"
	})
	waitFor(t, "the pings to stop", 10*time.Second, func() bool {
		return strings.Contains(docker(t, "logs", "orbit-master"), "PING STOPPED")
	})
}

func TestDeleteDeadWorker(t *testing.T) {
	// 1. Start 1 master and 3 workers.
	startContainer(t)

	waitFor(t, "startup discovery to end", 30*time.Second, func() bool {
		return strings.Contains(docker(t, "logs", "orbit-master"), "DISCOVERY ENDED")
	})
	if got := onlineWorkers(t); got != 3 {
		t.Fatalf("at start: got %d workers, want 3", got)
	}

	// 2. Kill the first worker, so the master can't reach it.
	id := workerID(t, "e2e-worker-1")
	docker(t, "kill", "e2e-worker-1")

	// 3. The delete still works, and says to stop the worker by hand.
	out := docker(t, "exec", "orbit-master", "orbit", "nodes", "delete", id, "--yes")
	if !strings.Contains(out, "Stop it yourself on the worker machine") {
		t.Errorf("delete output:\n%s", out)
	}

	// 4. The master forgot it, still knows the other 2, and stopped pinging it.
	if nodeListed(t, id) {
		t.Errorf("node %s is still on the master", id)
	}
	if got := onlineWorkers(t); got != 2 {
		t.Errorf("after delete: got %d workers, want 2", got)
	}
	waitFor(t, "the pings to stop", 10*time.Second, func() bool {
		return strings.Contains(docker(t, "logs", "orbit-master"), "PING STOPPED")
	})
}
