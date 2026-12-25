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
	t.Log("step 1: the master paired with 3 workers")

	// 2. Delete the first worker's node.
	id := workerID(t, "e2e-worker-1")
	t.Logf("step 2: deleting node %s (e2e-worker-1)", id)
	out := docker(t, "exec", "orbit-master", "orbit", "nodes", "delete", id, "--yes")
	t.Logf("delete output:\n%s", out)
	if !strings.Contains(out, "deleted") {
		t.Errorf("delete didn't report success, output:\n%s", out)
	}

	// 3. The master forgot it and still knows the other 2.
	t.Log("step 3: checking the node is gone and 2 workers are left")
	if nodeListed(t, id) {
		t.Errorf("node %s is still on the master", id)
	}
	if got := onlineWorkers(t); got != 2 {
		t.Errorf("after delete: got %d workers, want 2", got)
	}

	// 4. The worker stopped by itself, and the master stopped pinging it.
	t.Log("step 4: checking the worker and its pings stopped")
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
	t.Log("step 1: the master paired with 3 workers")

	// 2. Kill the first worker, so the master can't reach it.
	id := workerID(t, "e2e-worker-1")
	t.Logf("step 2: killing worker %s (e2e-worker-1)", id)
	docker(t, "kill", "e2e-worker-1")

	// 3. The delete still works, and says to stop the worker by hand.
	t.Log("step 3: deleting the dead worker's node")
	out := docker(t, "exec", "orbit-master", "orbit", "nodes", "delete", id, "--yes")
	t.Logf("delete output:\n%s", out)
	if !strings.Contains(out, "Stop it yourself on the worker machine") {
		t.Errorf("delete didn't say to stop the worker by hand, output:\n%s", out)
	}

	// 4. The master forgot it, still knows the other 2, and stopped pinging it.
	t.Log("step 4: checking the node is gone, 2 workers are left and its pings stopped")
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
