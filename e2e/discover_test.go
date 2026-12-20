//go:build e2e

package e2e

import (
	"strings"
	"testing"
	"time"
)

func TestDiscoverNewWorkers(t *testing.T) {
	// 1. Start 1 master and 3 workers.
	startContainer(t)

	// 2. Wait until the master's own startup discovery is over.
	waitFor(t, "startup discovery to end", 30*time.Second, func() bool {
		return strings.Contains(docker(t, "logs", "orbit-master"), "DISCOVERY ENDED")
	})
	if got := onlineWorkers(t); got != 3 {
		t.Fatalf("at start: got %d workers, want 3", got)
	}

	// 3. Add 2 more workers: 3 -> 5.
	AddNewWorker(t)

	// 4. The master must not know them yet.
	if got := onlineWorkers(t); got != 3 {
		t.Fatalf("before discover: got %d workers, want 3", got)
	}

	// 5. Run the command we are testing (takes about 12s).
	out := docker(t, "exec", "orbit-master", "orbit", "nodes", "discover")
	if !strings.Contains(out, "2 new nodes found") {
		t.Errorf("discover output:\n%s", out)
	}

	// 6. Now the master knows all 5.
	if got := onlineWorkers(t); got != 5 {
		t.Errorf("after discover: got %d workers, want 5", got)
	}
}
