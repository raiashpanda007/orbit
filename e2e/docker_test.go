//go:build e2e

package e2e

import (
	"os/exec"
	"testing"
	"time"
)

// startContainer starts 1 master and 3 workers, and removes them when the test ends.
func startContainer(t *testing.T) {
	t.Helper()
	compose := []string{"compose", "-f", "docker-compose.infra.yml"}

	t.Cleanup(func() {
		// The logs are lost once the containers are removed, so print them first.
		if t.Failed() {
			logs, _ := exec.Command("docker", append(compose, "logs", "--no-color", "--tail", "100")...).CombinedOutput()
			t.Logf("test failed, daemon logs:\n%s", logs)
		}
		t.Log("removing containers")
		out, err := exec.Command("docker", append(compose, "down", "-v")...).CombinedOutput()
		if err != nil {
			t.Errorf("docker compose down: %v\n%s", err, out)
		}
	})

	t.Log("starting 1 master and 3 workers")
	start := time.Now()
	out, err := exec.Command("docker", append(compose, "up", "-d", "--build", "--wait")...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker compose up: %v\n%s", err, out)
	}
	t.Logf("containers are up (took %.1fs)", time.Since(start).Seconds())
}

// docker runs one docker command and returns its output.
func docker(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// AddNewWorker adds 2 more workers: 3 -> 5. The running containers are left alone.
func AddNewWorker(t *testing.T) {
	t.Helper()
	t.Log("adding 2 workers: 3 -> 5")
	compose := []string{"compose", "-f", "docker-compose.infra.yml", "up", "-d", "--no-recreate", "--wait", "--scale", "worker=5"}
	docker(t, compose...)
}
