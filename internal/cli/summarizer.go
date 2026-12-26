package cli

import (
	"context"

	"sakura/internal/agent"
	"sakura/internal/config"
	"sakura/internal/providers"
	"sakura/internal/sakuraruntime"
)

func summarizerFactory(resolved config.ResolvedConfig, newProvider func(config.ProviderProfile) (sakuraruntime.Provider, error)) func(context.Context, string) (agent.Provider, error) {
	return providers.CompactionSummarizerFactory(resolved.Provider, resolved.Preferences.EffectiveCompactionModel(), resolved.Providers, newProvider)
}
