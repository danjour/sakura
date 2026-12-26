package cli

import (
	"context"
	"io"
	"strings"

	"sakura/internal/sakuraaccount"
)

type sakuraAccountAPI interface {
	Models(ctx context.Context) ([]sakuraaccount.ModelInfo, error)
}

// resolveSakuraAccountClient returns nil when no profile targets the account API.
func resolveSakuraAccountClient(deps appDeps) sakuraAccountAPI {
	if deps.newSakuraAccountClient != nil {
		client, err := deps.newSakuraAccountClient()
		if err != nil {
			return nil
		}
		return client
	}
	resolved, code := resolveCommandCenterConfig(io.Discard, deps)
	if code != exitSuccess {
		return nil
	}
	profile, ok := permissionJudgeSakuraProfile(resolved)
	if !ok {
		return nil
	}
	authed := discoveryCredentialProfile(profile)
	if strings.TrimSpace(authed.APIKey) == "" {
		return nil
	}
	return sakuraaccount.NewClient(authed.APIKey)
}
