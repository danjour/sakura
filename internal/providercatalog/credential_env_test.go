package providercatalog

import (
	"reflect"
	"testing"
)

func TestWithoutSakuraCredentialsDropsBothSakuraKeyVars(t *testing.T) {
	env := []string{
		"PATH=/usr/bin",
		"SAKURA_API_KEY=sakura-sk-primary",
		"SAKURA_API_KEY=sakura-sk-catalog",
		"sakura_api_key=sakura-sk-lowercase",
		"SAKURA_API_KEY_HINT=keep",
		"MALFORMED",
		"HOME=/home/u",
	}
	original := append([]string(nil), env...)

	got := WithoutSakuraCredentials(env)
	want := []string{"PATH=/usr/bin", "SAKURA_API_KEY_HINT=keep", "MALFORMED", "HOME=/home/u"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("WithoutSakuraCredentials() = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(env, original) {
		t.Fatal("WithoutSakuraCredentials modified its input")
	}
}

func TestSakuraCredentialEnvVarsReturnsACopy(t *testing.T) {
	names := SakuraCredentialEnvVars()
	names[0] = "MUTATED"
	if SakuraCredentialEnvVars()[0] != "SAKURA_API_KEY" {
		t.Fatal("SakuraCredentialEnvVars exposed its backing slice")
	}
}

func TestSakuraCredentialEnvVarsCoverCatalogAuthVars(t *testing.T) {
	descriptor, ok := Get(SakuraID)
	if !ok {
		t.Fatal("Sakura descriptor missing")
	}
	for _, name := range descriptor.AuthEnvVars {
		if !isSakuraCredentialEnvVar(name) {
			t.Fatalf("catalog auth var %s is not in the Sakura credential env set", name)
		}
	}
}
