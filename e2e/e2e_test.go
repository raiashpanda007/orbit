//go:build e2e

package e2e

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

var binDir string

func buildMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "orbit-bin")
	if err != nil {
		panic(err)
	}
	binDir = dir
	out, err := exec.Command("go", "build", "-o", binDir, "../cmd/...").CombinedOutput()
	if err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(binDir)
	os.Exit(code)

}

// startContainer starts 1 master and 3 workers, and removes them when the test ends.
func startContainer(t *testing.T) {
	t.Helper()
	compose := []string{"compose", "-f", "docker-compose.infra.yml"}

	t.Cleanup(func() {
		out, err := exec.Command("docker", append(compose, "down", "-v")...).CombinedOutput()
		if err != nil {
			t.Errorf("docker compose down: %v\n%s", err, out)
		}
	})

	out, err := exec.Command("docker", append(compose, "up", "-d", "--build", "--wait")...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker compose up: %v\n%s", err, out)
	}
}

func TestMain(m *testing.M) {
	// test build should have seperate
	buildMain(m)
}

func TestWorkersPair(t *testing.T) {
	startContainer(t)

	// Discovery takes a moment, so keep checking for up to 30s.
	var out []byte
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		out, _ = exec.Command("docker", "exec", "orbit-master", "orbit", "nodes", "list").CombinedOutput()
		if strings.Count(string(out), "ONLINE") == 3 {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("want 3 ONLINE workers, last output:\n%s", out)
}
