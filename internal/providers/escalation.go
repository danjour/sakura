package providers

import (
	"context"

	"sakura/internal/config"
	"sakura/internal/sakuraruntime"
)

func EscalationSwitchers(
	profile config.ProviderProfile,
	provider sakuraruntime.Provider,
	newProvider func(config.ProviderProfile) (sakuraruntime.Provider, error),
	onSwitch func(modelID string),
) (
	func(context.Context, string) (sakuraruntime.Provider, error),
	func(context.Context, string) (sakuraruntime.TurnSessionProvider, error),
) {
	if newProvider == nil {
		return nil, nil
	}
	switchTo := func(modelID string) (config.ProviderProfile, sakuraruntime.Provider, error) {
		switched := profile
		switched.Model = modelID
		provider, err := newProvider(switched)
		return switched, provider, err
	}

	modelSwitcher := func(_ context.Context, modelID string) (sakuraruntime.Provider, error) {
		_, switchedProvider, err := switchTo(modelID)
		if err != nil {
			return nil, err
		}
		if switchedProvider == nil {
			return nil, nil
		}
		if onSwitch != nil {
			onSwitch(modelID)
		}
		return switchedProvider, nil
	}

	turnSessions, _ := OptimizedTurnSessions(profile, provider, Options{})
	if turnSessions == nil {
		return modelSwitcher, nil
	}

	sessionSwitcher := func(_ context.Context, modelID string) (sakuraruntime.TurnSessionProvider, error) {
		switchedProfile, switchedProvider, err := switchTo(modelID)
		if err != nil {
			return nil, err
		}
		if switchedProvider == nil {
			return nil, nil
		}
		if onSwitch != nil {
			onSwitch(modelID)
		}
		if optimized, ok := OptimizedTurnSessions(switchedProfile, switchedProvider, Options{}); ok {
			return optimized, nil
		}
		return DefaultTurnSessions(switchedProfile, switchedProvider, Options{}), nil
	}
	return modelSwitcher, sessionSwitcher
}
