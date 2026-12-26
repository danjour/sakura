package config

import (
	"strings"
	"testing"

	"sakura/internal/gateway"
)

func TestIsSakuraProfileRequiresGatewayBaseURL(t *testing.T) {
	var gatewayURL = gateway.BaseURL
	cases := []struct {
		name    string
		profile ProviderProfile
		want    bool
	}{
		{"name sakura without url", ProviderProfile{Name: "sakura"}, true},
		{"catalog sakura without url", ProviderProfile{Name: "work", CatalogID: "sakura"}, true},
		{"catalog id is normalized", ProviderProfile{Name: "work", CatalogID: " Sakura "}, true},
		{"gatewayURL url", ProviderProfile{Name: "sakura", CatalogID: "sakura", BaseURL: gatewayURL}, true},
		{"gatewayURL url with trailing slash", ProviderProfile{Name: "work", CatalogID: "sakura", BaseURL: gatewayURL + "/"}, true},
		{"gatewayURL url with uppercase host", ProviderProfile{Name: "work", CatalogID: "sakura", BaseURL: strings.ToUpper(strings.TrimSuffix(gateway.BaseURL, "/v1")) + "/v1"}, true},
		{"gatewayURL url with surrounding spaces", ProviderProfile{Name: "work", CatalogID: "sakura", BaseURL: " " + gatewayURL + " "}, true},
		{"catalog sakura on a custom endpoint", ProviderProfile{Name: "meu-gw", CatalogID: "sakura", BaseURL: "https://openrouter.ai/api/v1"}, false},
		{"name sakura on a custom endpoint", ProviderProfile{Name: "sakura", BaseURL: "https://openrouter.ai/api/v1"}, false},
		{"custom endpoint with a sakura key env", ProviderProfile{Name: "meu-gw", CatalogID: "sakura", BaseURL: "http://localhost:4000/v1", APIKeyEnv: "SAKURA_API_KEY"}, false},
		{"gatewayURL lookalike host", ProviderProfile{Name: "meu-gw", CatalogID: "sakura", BaseURL: strings.TrimSuffix(gateway.BaseURL, "/v1") + ".evil.example/v1"}, false},
		{"gatewayURL host on another path", ProviderProfile{Name: "meu-gw", CatalogID: "sakura", BaseURL: strings.TrimSuffix(gateway.BaseURL, "/v1") + "/other"}, false},
		{"other profile without url", ProviderProfile{Name: "work"}, false},
		{"other catalog on its own url", ProviderProfile{Name: "or", CatalogID: "openrouter", BaseURL: "https://openrouter.ai/api/v1"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.profile.IsSakuraProfile(); got != tc.want {
				t.Fatalf("IsSakuraProfile() = %v, want %v for %#v", got, tc.want, tc.profile)
			}
		})
	}
}
