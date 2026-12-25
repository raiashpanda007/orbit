//go:build e2e

package e2e

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestWorkersPair(t *testing.T) {
	startContainer(t)

	// Discovery takes a moment, so keep checking for up to 30s.
	t.Log("waiting for the master to pair with 3 workers")
	var out []byte
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		out, _ = exec.Command("docker", "exec", "orbit-master", "orbit", "nodes", "list").CombinedOutput()
		if strings.Count(string(out), "ONLINE") == 3 {
			t.Logf("all 3 workers are ONLINE:\n%s", out)
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("want 3 ONLINE workers, last output:\n%s", out)
}
