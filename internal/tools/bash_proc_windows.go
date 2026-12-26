//go:build windows

package tools

import (
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"sakura/internal/execution"
	sakuraSandbox "sakura/internal/sandbox"
)

var bashWaitDelay = 2 * time.Second

func hardenProcessLifetime(command *exec.Cmd) {
	command.WaitDelay = bashWaitDelay
	command.Cancel = func() error {
		if command.Process == nil {
			return nil
		}
		return execution.KillProcessTree(command.Process.Pid)
	}
}

func applyWindowsShellCommandLine(command *exec.Cmd, commandText string, wrapped bool, cmdFallback bool) {
	if wrapped || !cmdFallback {
		return
	}
	command.SysProcAttr = &syscall.SysProcAttr{CmdLine: sakuraSandbox.WindowsShellCommandLine(commandText)}
}

// detachConsole gives command its own hidden console, so a helper running
// while the TUI is on screen cannot touch the terminal state.
func detachConsole(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}
