//go:build windows

package tui

import "sakura/internal/execution"

func accountLoginKillSobras(pid int) {
	_ = execution.KillProcessTree(pid)
}
