//go:build !windows

package acpclient

import (
	"os/exec"

	"sakura/internal/execution"
)

func startAgentProcess(cmd *exec.Cmd) (func(), error) {
	execution.ConfigureProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return func() { _ = execution.KillProcessGroup(cmd.Process.Pid) }, nil
}
