package cli

import (
	"path/filepath"
	"testing"
	"time"

	"sakura/internal/config"
	"sakura/internal/oauth"
)

func TestSetupRequiredRecognizesOAuthLogin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tok.json")
	t.Setenv("SAKURA_OAUTH_STORAGE", "file")
	t.Setenv("SAKURA_OAUTH_TOKENS_PATH", path)
	store, err := oauth.NewStore(oauth.StoreOptions{FilePath: path})
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if err := store.Save(oauth.ProviderKey("sakura"), oauth.Token{AccessToken: "tok", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatalf("seed token: %v", err)
	}

	loggedIn := config.ResolvedConfig{Provider: config.ProviderProfile{Name: "sakura", CatalogID: "sakura", APIKeyEnv: "SAKURA_API_KEY"}}
	if setupRequired(loggedIn) {
		t.Fatal("a provider with a stored OAuth login must not require onboarding")
	}

	if _, err := store.Delete(oauth.ProviderKey("sakura")); err != nil {
		t.Fatalf("delete token: %v", err)
	}
	noLogin := config.ResolvedConfig{Provider: config.ProviderProfile{Name: "sakura", CatalogID: "sakura", APIKeyEnv: "SAKURA_API_KEY"}}
	if !setupRequired(noLogin) {
		t.Fatal("a keyless provider with no OAuth login must require onboarding")
	}
}
