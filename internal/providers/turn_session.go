package providers

import (
	"sakura/internal/config"
	"sakura/internal/sakuraruntime"
)

func OptimizedTurnSessions(profile config.ProviderProfile, provider sakuraruntime.Provider, options Options) (sakuraruntime.TurnSessionProvider, bool) {
	if _, err := resolveProfile(profile, options); err != nil {
		return nil, false
	}
	return nil, false
}

func DefaultTurnSessions(profile config.ProviderProfile, provider sakuraruntime.Provider, options Options) sakuraruntime.TurnSessionProvider {
	caps, err := resolveCapabilities(profile, options)
	if err != nil {
		caps = sakuraruntime.ProviderCapabilities{}
	}
	return sakuraruntime.NewProviderTurnSessionProvider(provider, caps)
}
