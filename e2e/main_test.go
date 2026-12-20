//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"testing"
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
	fmt.Println("BUILD PASSED")
	code := m.Run()
	os.RemoveAll(binDir)
	os.Exit(code)

}

func TestMain(m *testing.M) {
	// test build should have seperate
	buildMain(m)
}
