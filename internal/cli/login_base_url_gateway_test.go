package cli

import (
	"sakura/internal/gateway"
	"testing"

	"sakura/internal/config"
	"sakura/internal/sakuraaccount"
)

func customEndpointProfile(key string) config.ProviderProfile {
	return config.ProviderProfile{
		Name:         "meu-gw",
		CatalogID:    "sakura",
		ProviderKind: config.ProviderKindOpenAICompatible,
		BaseURL:      "https://openrouter.ai/api/v1",
		APIKey:       key,
		Model:        "llama3",
	}
}

func gatewayProfile(key string) config.ProviderProfile {
	return config.ProviderProfile{
		Name:         "sakura",
		CatalogID:    "sakura",
		ProviderKind: config.ProviderKindOpenAICompatible,
		BaseURL:      gateway.BaseURL,
		APIKey:       key,
	}
}

func TestSakuraAccountClientNeverCarriesCustomEndpointKey(t *testing.T) {
	custom, gateway := customEndpointProfile("sk-third-party"), gatewayProfile("sk-sakura")
	resolveWith := func(providers ...config.ProviderProfile) appDeps {
		deps := commandCenterDeps(t)
		deps.resolveConfig = func(string, config.Overrides) (config.ResolvedConfig, error) {
			return config.ResolvedConfig{ActiveProvider: custom.Name, Provider: custom, Providers: providers}, nil
		}
		return deps
	}

	if client := resolveSakuraAccountClient(resolveWith(custom)); client != nil {
		t.Fatal("custom-only config built an account client; it would send its key elsewhere")
	}
	account, ok := resolveSakuraAccountClient(resolveWith(custom, gateway)).(*sakuraaccount.Client)
	if !ok || account.APIKey != "sk-sakura" {
		t.Fatalf("client = %#v, want a client carrying the sakura key", account)
	}
}
