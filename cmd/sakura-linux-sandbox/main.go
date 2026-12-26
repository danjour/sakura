//go:build linux

package main

import (
	"os"
	"runtime"

	"sakura/internal/sandbox"
)

func main() {
	runtime.LockOSThread()
	os.Exit(sandbox.RunLinuxSandboxHelper(os.Args[1:], os.Stderr))
}
