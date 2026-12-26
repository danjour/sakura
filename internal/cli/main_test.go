package cli

import (
	"os"
	"testing"

	"sakura/internal/i18n"
	"sakura/internal/sandbox"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case sandbox.WindowsCommandRunnerSubcommand:
			os.Exit(sandbox.RunWindowsSandboxCommandRunner(os.Args[2:], os.Stderr))
		case sandbox.WindowsSandboxSetupSubcommand:
			os.Exit(sandbox.RunWindowsSandboxSetup(os.Args[2:], os.Stderr))
		}
	}
	if err := os.Setenv("SAKURA_CRED_STORAGE", "file"); err != nil {
		panic(err)
	}
	if err := os.Setenv("SAKURA_LANG", "pt"); err != nil {
		panic(err)
	}
	i18n.SetLanguage(i18n.PTBR)
	os.Exit(m.Run())
}
