package cli

import (
	"context"
	"testing"

	"sakura/internal/sakuraaccount"
)

type fakeSakuraAccount struct {
	models    []sakuraaccount.ModelInfo
	modelsErr error
}

func (f *fakeSakuraAccount) Models(context.Context) ([]sakuraaccount.ModelInfo, error) {
	return f.models, f.modelsErr
}

func accountDeps(t *testing.T, fake *fakeSakuraAccount) appDeps {
	t.Helper()
	deps := commandCenterDeps(t)
	deps.newSakuraAccountClient = func() (sakuraAccountAPI, error) {
		return fake, nil
	}
	return deps
}
