package cli

import (
	"testing"

	"sakura/internal/config"
)

func TestResolveUsableProviderFallsBackToConnectedProvider(t *testing.T) {
	withAuthStore(t)
	keyless := config.ProviderProfile{Name: "work", ProviderKind: config.ProviderKindOpenAICompatible}
	connected := config.ProviderProfile{Name: "openai", CatalogID: "openai", Model: "gpt-5", APIKeyStored: true, AuthMethod: config.AuthMethodAPIKey}

	got := resolveUsableProvider(config.ResolvedConfig{ActiveProvider: "work", Provider: keyless, Providers: []config.ProviderProfile{keyless, connected}})
	if got.Provider.Name != "openai" || got.ActiveProvider != "openai" {
		t.Fatalf("provider=%q active=%q, want openai/openai", got.Provider.Name, got.ActiveProvider)
	}

	got = resolveUsableProvider(config.ResolvedConfig{ActiveProvider: "work", Provider: keyless, Providers: []config.ProviderProfile{keyless}})
	if got.Provider.Name != "work" || got.ActiveProvider != "work" {
		t.Fatalf("provider=%q active=%q, want work/work when nothing else is connected", got.Provider.Name, got.ActiveProvider)
	}
}
