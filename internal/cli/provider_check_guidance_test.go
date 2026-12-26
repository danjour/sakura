package cli

import (
	"bytes"
	"context"
	"sakura/internal/gateway"
	"strings"
	"testing"

	"sakura/internal/config"
	"sakura/internal/providerhealth"
	"sakura/internal/sakuraruntime"
)

func TestRunProvidersCheckMissingKeyPrintsNextAction(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	deps := commandCenterDeps(t)
	deps.resolveConfig = func(string, config.Overrides) (config.ResolvedConfig, error) {
		profile := providerCheckGuidanceProfile()
		return config.ResolvedConfig{ActiveProvider: "sakura", Provider: profile, Providers: []config.ProviderProfile{profile}, MaxTurns: 7}, nil
	}
	deps.newProvider = func(config.ProviderProfile) (sakuraruntime.Provider, error) {
		t.Fatal("newProvider should not run with a missing API key")
		return nil, nil
	}

	exitCode := runWithDeps([]string{"providers", "check", "sakura"}, &stdout, &stderr, deps)

	if exitCode != exitProvider {
		t.Fatalf("exit code = %d, want %d", exitCode, exitProvider)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	output := stderr.String()
	if !strings.Contains(output, "o provedor sakura precisa de chave de API; defina SAKURA_API_KEY") {
		t.Fatalf("missing key error did not name env var: %q", output)
	}
	if !strings.Contains(output, "próximo: defina SAKURA_API_KEY e rode de novo sakura providers check sakura") {
		t.Fatalf("missing next action: %q", output)
	}
}

func TestRunProvidersCheckMissingKeyDoesNotLeakSecrets(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	deps := commandCenterDeps(t)
	deps.resolveConfig = func(string, config.Overrides) (config.ResolvedConfig, error) {
		profile := providerCheckGuidanceProfile()
		profile.BaseURL = "https://user:base-secret@api.groq.com/openai/v1?api_key=query-secret"
		profile.AuthHeader = "Authorization"
		profile.CustomHeaders = map[string]string{"X-Token": "custom-secret"}
		return config.ResolvedConfig{ActiveProvider: "sakura", Provider: profile, Providers: []config.ProviderProfile{profile}, MaxTurns: 7}, nil
	}

	exitCode := runWithDeps([]string{"providers", "check", "sakura"}, &stdout, &stderr, deps)

	if exitCode != exitProvider {
		t.Fatalf("exit code = %d, want %d", exitCode, exitProvider)
	}
	output := stdout.String() + stderr.String()
	for _, leaked := range []string{"base-secret", "query-secret", "custom-secret", "user:"} {
		if strings.Contains(output, leaked) {
			t.Fatalf("providers check leaked %q: %q", leaked, output)
		}
	}
	if strings.Contains(output, "Authorization:") || strings.Contains(output, "Bearer ") {
		t.Fatalf("providers check leaked auth header material: %q", output)
	}
}

func TestRunProvidersCheckConnectivitySkippedPrintsNextAction(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	deps := commandCenterDeps(t)

	exitCode := runWithDeps([]string{"providers", "check", "work"}, &stdout, &stderr, deps)

	if exitCode != exitSuccess {
		t.Fatalf("exit code = %d, want %d: %s", exitCode, exitSuccess, stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, "próximo: rode sakura providers check work --connectivity") {
		t.Fatalf("missing connectivity next action: %q", output)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunProvidersCheckConnectivityFailurePrintsGuidance(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	deps := commandCenterDeps(t)
	deps.resolveConfig = func(string, config.Overrides) (config.ResolvedConfig, error) {
		profile := config.ProviderProfile{
			Name:         "local",
			ProviderKind: config.ProviderKindOpenAICompatible,
			BaseURL:      "https://api.example.com/v1",
			APIKey:       "sk-test-secret",
			Model:        "custom-model",
		}
		return config.ResolvedConfig{ActiveProvider: "local", Provider: profile, Providers: []config.ProviderProfile{profile}, MaxTurns: 7}, nil
	}
	deps.probeProviderHealth = func(context.Context, providerhealth.Options) providerhealth.Result {
		return providerhealth.Result{
			Status: providerhealth.StatusFail,
			Checks: []providerhealth.Check{
				{ID: "provider.connectivity", Status: providerhealth.StatusFail, Category: providerhealth.CategoryAuth, Message: "Provider endpoint returned 401: invalid API key"},
			},
		}
	}

	exitCode := runWithDeps([]string{"providers", "check", "local", "--connectivity"}, &stdout, &stderr, deps)

	if exitCode != exitProvider {
		t.Fatalf("exit code = %d, want %d", exitCode, exitProvider)
	}
	output := stdout.String()
	if !strings.Contains(output, "provider.connectivity: Provider endpoint returned 401: invalid API key") {
		t.Fatalf("missing primary health check message: %q", output)
	}
	if !strings.Contains(output, "próximo: confira a chave de API, a URL base e o modelo, depois rode de novo sakura providers check local --connectivity") {
		t.Fatalf("missing connectivity failure next action: %q", output)
	}
	if strings.Contains(output, "sk-test-secret") {
		t.Fatalf("providers check leaked API key: %q", output)
	}
}

func TestRunProvidersCheckConnectivityOKPrintsExecNextAction(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	deps := commandCenterDeps(t)
	deps.probeProviderHealth = func(context.Context, providerhealth.Options) providerhealth.Result {
		return providerhealth.Result{
			Status: providerhealth.StatusPass,
			Checks: []providerhealth.Check{
				{ID: "provider.connectivity", Status: providerhealth.StatusPass, Message: "reachable"},
			},
		}
	}

	exitCode := runWithDeps([]string{"providers", "check", "work", "--connectivity"}, &stdout, &stderr, deps)

	if exitCode != exitSuccess {
		t.Fatalf("exit code = %d, want %d: %s", exitCode, exitSuccess, stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, `próximo: rode sakura exec "hello" --model gpt-4.1`) {
		t.Fatalf("missing ready next action: %q", output)
	}
}

func TestProviderCheckNextActionsOmitUnsafeProviderName(t *testing.T) {
	const hostileName = "$(touch pwned)"
	profile := config.ProviderProfile{Name: hostileName, ProviderKind: config.ProviderKindOpenAICompatible, APIKey: "sk-test", Model: "model-a"}
	failHealth := providerhealth.Result{Status: providerhealth.StatusFail}
	warnHealth := providerhealth.Result{Status: providerhealth.StatusWarn}
	cases := []struct {
		name         string
		connectivity bool
		health       providerhealth.Result
		want         string
	}{
		{name: "without connectivity", want: "run sakura providers check --connectivity"},
		{name: "connectivity fail", connectivity: true, health: failHealth, want: "verify the API key, base URL, and model, then rerun sakura providers check --connectivity"},
		{name: "connectivity warn", connectivity: true, health: warnHealth, want: "review the warning, then rerun sakura providers check --connectivity"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got := providerCheckNextActions(profile, tt.connectivity, tt.health)
			if len(got) != 1 || got[0] != tt.want {
				t.Fatalf("providerCheckNextActions() = %#v, want %#v", got, []string{tt.want})
			}
			if strings.Contains(got[0], hostileName) {
				t.Fatalf("hostile provider name rendered in next action: %q", got[0])
			}
		})
	}
}

func TestProviderCheckNextActionsHumanOmitUnsafeProviderName(t *testing.T) {
	const hostileName = "`touch pwned`"
	profile := config.ProviderProfile{Name: hostileName, ProviderKind: config.ProviderKindOpenAICompatible, APIKey: "sk-test", Model: "model-a"}
	failHealth := providerhealth.Result{Status: providerhealth.StatusFail}
	cases := []struct {
		name         string
		connectivity bool
		health       providerhealth.Result
		want         string
	}{
		{name: "without connectivity", want: "rode sakura providers check --connectivity"},
		{name: "connectivity fail", connectivity: true, health: failHealth, want: "confira a chave de API, a URL base e o modelo, depois rode de novo sakura providers check --connectivity"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got := providerCheckNextActionsHuman(profile, tt.connectivity, tt.health)
			if len(got) != 1 || got[0] != tt.want {
				t.Fatalf("providerCheckNextActionsHuman() = %#v, want %#v", got, []string{tt.want})
			}
			if strings.Contains(got[0], hostileName) {
				t.Fatalf("hostile provider name rendered in human next action: %q", got[0])
			}
		})
	}
}

func TestProviderCheckReadyActionsOmitUnsafeModel(t *testing.T) {
	health := providerhealth.Result{Status: providerhealth.StatusPass}
	for _, model := range []string{"$(touch pwned)", "`touch pwned`"} {
		profile := config.ProviderProfile{Name: "work", ProviderKind: config.ProviderKindOpenAICompatible, APIKey: "sk-test", Model: model}
		gotJSON := providerCheckNextActions(profile, true, health)
		if len(gotJSON) != 1 || gotJSON[0] != "provider is ready" {
			t.Fatalf("providerCheckNextActions(model %q) = %#v, want provider-ready fallback", model, gotJSON)
		}
		gotHuman := providerCheckNextActionsHuman(profile, true, health)
		if len(gotHuman) != 1 || gotHuman[0] != "provedor pronto" {
			t.Fatalf("providerCheckNextActionsHuman(model %q) = %#v, want provider-ready fallback", model, gotHuman)
		}
	}
}

func TestProviderCheckMissingKeyNextActionOmitsUnsafeProviderName(t *testing.T) {
	const hostileName = "$(touch pwned)"
	profile := providerCheckGuidanceProfile()
	profile.Name = hostileName

	got := providerCheckMissingKeyNextAction(profile)
	want := "defina SAKURA_API_KEY e rode de novo sakura providers check"
	if got != want {
		t.Fatalf("providerCheckMissingKeyNextAction() = %q, want %q", got, want)
	}
	if strings.Contains(got, hostileName) {
		t.Fatalf("hostile provider name rendered in missing-key action: %q", got)
	}
}

func providerCheckGuidanceProfile() config.ProviderProfile {
	return config.ProviderProfile{
		Name:         "sakura",
		ProviderKind: config.ProviderKindOpenAICompatible,
		CatalogID:    "sakura",
		BaseURL:      gateway.BaseURL,
		APIKeyEnv:    "SAKURA_API_KEY",
		Model:        "muse-spark-1.3-contributor",
	}
}

func TestRunProvidersCheckConnectivityKeylessCitesConnect(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	deps := commandCenterDeps(t)
	deps.resolveConfig = func(string, config.Overrides) (config.ResolvedConfig, error) {
		profile := providerCheckGuidanceProfile()
		return config.ResolvedConfig{ActiveProvider: "sakura", Provider: profile, Providers: []config.ProviderProfile{profile}, MaxTurns: 7}, nil
	}
	deps.probeProviderHealth = func(context.Context, providerhealth.Options) providerhealth.Result {
		return providerhealth.Result{
			Status: providerhealth.StatusFail,
			Checks: []providerhealth.Check{
				{ID: "provider.auth", Status: providerhealth.StatusFail, Category: providerhealth.CategoryAuth, Message: "Provider sakura requires API credentials."},
			},
		}
	}

	exitCode := runWithDeps([]string{"providers", "check", "sakura", "--connectivity"}, &stdout, &stderr, deps)
	if exitCode != exitProvider {
		t.Fatalf("exit code = %d, want %d: %s", exitCode, exitProvider, stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, "sakura providers connect") {
		t.Fatalf("keyless connectivity advice must say how to connect: %q", output)
	}
}
