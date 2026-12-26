package cli

import (
	"os"
	"path/filepath"
	"testing"

	"sakura/internal/config"
)

func TestSakuraKeyPrecedenceInlineThenEnvThenSaved(t *testing.T) {
	withAuthStore(t)
	t.Setenv("SAKURA_CRED_STORAGE", "encrypted-file")
	configPath := filepath.Join(t.TempDir(), "sakura", "config.json")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := config.ProviderKeyStoreAt(filepath.Dir(configPath))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Set("sakura", "sk-vault"); err != nil {
		t.Fatal(err)
	}
	userConfigPath := func() (string, error) { return configPath, nil }

	runtimeKey := func(profileJSON string, env map[string]string) string {
		t.Helper()
		if err := os.WriteFile(configPath, []byte(`{"providers":[`+profileJSON+`]}`), 0o600); err != nil {
			t.Fatal(err)
		}
		resolved, err := config.Resolve(config.ResolveOptions{UserConfigPath: configPath, Env: env})
		if err != nil {
			t.Fatal(err)
		}
		return applyStoredProviderKeyAt(resolved.Provider, userConfigPath).APIKey
	}

	withInline := `{"name":"sakura","catalogId":"sakura","apiKey":"sk-inline","apiKeyStored":true}`
	stored := `{"name":"sakura","catalogId":"sakura","apiKeyStored":true}`
	steps := []struct {
		name    string
		profile string
		env     map[string]string
		want    string
	}{
		{"inline beats env and vault", withInline, map[string]string{"SAKURA_API_KEY": "sk-env"}, "sk-inline"},
		{"env beats vault once inline is gone", stored, map[string]string{"SAKURA_API_KEY": "sk-env"}, "sk-env"},
		{"vault when nothing else is set", stored, map[string]string{}, "sk-vault"},
	}
	for _, step := range steps {
		if got := runtimeKey(step.profile, step.env); got != step.want {
			t.Errorf("%s: key = %q, want %q", step.name, got, step.want)
		}
	}
}
