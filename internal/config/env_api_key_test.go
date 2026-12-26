package config

import (
	"sakura/internal/gateway"
	"testing"
)

func TestEnvAPIKeyFallsBackToNamedEnv(t *testing.T) {
	profile := ProviderProfile{
		Name:      "sakura",
		CatalogID: "sakura",
		BaseURL:   gateway.BaseURL,
		APIKeyEnv: "SAKURA_API_KEY",
	}
	env := map[string]string{"SAKURA_API_KEY": "sk-sakura-long"}
	got := profile.EnvAPIKey(func(key string) string { return env[key] })
	if got != "sk-sakura-long" {
		t.Fatalf("EnvAPIKey() = %q, want SAKURA_API_KEY fallback", got)
	}
}

func TestEnvAPIKeyNeverFeedsForeignProfile(t *testing.T) {
	profile := ProviderProfile{
		Name:         "custom",
		ProviderKind: ProviderKindOpenAICompatible,
		BaseURL:      "https://proxy.example/v1",
		APIKeyEnv:    "OPENAI_API_KEY",
	}
	env := map[string]string{
		"SAKURA_API_KEY": "sk-sakura-short",
		"OPENAI_API_KEY": "sk-foreign",
	}
	got := profile.EnvAPIKey(func(key string) string { return env[key] })
	if got != "sk-foreign" {
		t.Fatalf("EnvAPIKey() = %q, want the profile's own named env", got)
	}
	if got == "sk-sakura-short" {
		t.Fatal("EnvAPIKey() leaked SAKURA_API_KEY to a foreign endpoint")
	}

	onlySakura := map[string]string{"SAKURA_API_KEY": "sk-sakura-short"}
	if got := profile.EnvAPIKey(func(key string) string { return onlySakura[key] }); got != "" {
		t.Fatalf("EnvAPIKey() = %q, want empty when only SAKURA_API_KEY is set for a foreign profile", got)
	}
}

func TestEnvAPIKeyAcceptsSakuraVarAsNamedEnv(t *testing.T) {
	profile := ProviderProfile{
		Name:      "sakura",
		CatalogID: "sakura",
		BaseURL:   gateway.BaseURL,
		APIKeyEnv: "SAKURA_API_KEY",
	}
	env := map[string]string{"SAKURA_API_KEY": "sk-sakura-short"}
	got := profile.EnvAPIKey(func(key string) string { return env[key] })
	if got != "sk-sakura-short" {
		t.Fatalf("EnvAPIKey() = %q, want the named SAKURA_API_KEY value", got)
	}
}

func TestEnvAPIKeyEmptyWhenNothingSet(t *testing.T) {
	profile := ProviderProfile{
		Name:      "sakura",
		CatalogID: "sakura",
		BaseURL:   gateway.BaseURL,
		APIKeyEnv: "SAKURA_API_KEY",
	}
	if got := profile.EnvAPIKey(func(string) string { return "" }); got != "" {
		t.Fatalf("EnvAPIKey() = %q, want empty", got)
	}
}

func TestResolveFlagAPIKeyBeatsEnv(t *testing.T) {
	path := writeConfig(t, `{
		"activeProvider": "sakura",
		"providers": [{
			"name": "sakura",
			"catalogID": "sakura"
		}]
	}`)

	resolved, err := Resolve(ResolveOptions{
		ProjectConfigPath: path,
		Env: map[string]string{
			"SAKURA_API_KEY": "sk-sakura-short",
		},
		Overrides: Overrides{Provider: ProviderProfile{APIKey: "sk-flag"}},
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if resolved.Provider.APIKey != "sk-flag" {
		t.Fatalf("APIKey = %q, want --api-key override to win", resolved.Provider.APIKey)
	}
}

func TestResolveEnvKeyBeatsStoredMarker(t *testing.T) {
	path := writeConfig(t, `{
		"activeProvider": "sakura",
		"providers": [{
			"name": "sakura",
			"catalogID": "sakura",
			"apiKeyStored": true
		}]
	}`)

	resolved, err := Resolve(ResolveOptions{
		UserConfigPath: path,
		Env:            map[string]string{"SAKURA_API_KEY": "sk-sakura-short"},
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if resolved.Provider.APIKey != "sk-sakura-short" {
		t.Fatalf("APIKey = %q, want env key before the stored credential", resolved.Provider.APIKey)
	}
	if !resolved.Provider.APIKeyStored {
		t.Fatal("APIKeyStored marker lost, want it preserved for the store lookup")
	}
}
