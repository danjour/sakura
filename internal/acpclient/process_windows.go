//go:build windows

package acpclient

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"

	"sakura/internal/execution"
)

func startAgentProcess(cmd *exec.Cmd) (func(), error) {
	// Keep the agent off our console, where it could rename the window.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	// Attach the suspended process before a wrapper can start descendants.
	job, err := execution.StartWindowsProcessJob(cmd, execution.WindowsJobOptions{KillOnJobClose: true})
	if err != nil {
		return nil, err
	}
	return func() {
		_ = job.Terminate()
		job.Close()
	}, nil
}
