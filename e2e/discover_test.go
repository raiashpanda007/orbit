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
	t.Log("step 2: the master paired with 3 workers")

	// 3. Add 2 more workers: 3 -> 5.
	t.Log("step 3: starting 2 more workers")
	AddNewWorker(t)

	// 4. The master must not know them yet.
	t.Log("step 4: checking the master still knows only 3")
	if got := onlineWorkers(t); got != 3 {
		t.Fatalf("before discover: got %d workers, want 3", got)
	}

	// 5. Run the command we are testing (takes about 12s).
	t.Log("step 5: running orbit nodes discover (about 12s)")
	out := docker(t, "exec", "orbit-master", "orbit", "nodes", "discover")
	t.Logf("discover output:\n%s", out)
	if !strings.Contains(out, "2 new nodes found") {
		t.Errorf("discover didn't report 2 new nodes, output:\n%s", out)
	}

	// 6. Now the master knows all 5.
	t.Log("step 6: checking the master knows all 5")
	if got := onlineWorkers(t); got != 5 {
		t.Errorf("after discover: got %d workers, want 5", got)
	}
}
