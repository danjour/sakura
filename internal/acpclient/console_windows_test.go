//go:build windows

package acpclient

import (
	"os"
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

// An agent sharing our console can rename its window: Claude Code sets the
// title to "claude".
func TestStartAgentProcessDoesNotShareConsole(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	terminate, err := startAgentProcess(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer terminate()
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("creation flags = %#x, want CREATE_NO_WINDOW", cmd.SysProcAttr.CreationFlags)
	}
	_ = cmd.Wait()
}
