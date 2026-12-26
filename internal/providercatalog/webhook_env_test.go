package providercatalog

import (
	"reflect"
	"testing"
)

func TestWithoutSakuraCredentialsDropsWebhookURLKeepsSummary(t *testing.T) {
	env := []string{
		"PATH=/usr/bin",
		"SAKURA_API_KEY=sakura-sk-primary",
		"SAKURA_NOTIFY_WEBHOOK_URL=https://hooks.example.test/token-secret",
		"sakura_notify_webhook_url=https://hooks.example.test/lowercase",
		"SAKURA_NOTIFY_WEBHOOK_SUMMARY=nightly audit run",
		"HOME=/home/u",
	}
	original := append([]string(nil), env...)

	got := WithoutSakuraCredentials(env)
	want := []string{
		"PATH=/usr/bin",
		"SAKURA_NOTIFY_WEBHOOK_SUMMARY=nightly audit run",
		"HOME=/home/u",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("WithoutSakuraCredentials() = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(env, original) {
		t.Fatal("WithoutSakuraCredentials modified its input")
	}
}
