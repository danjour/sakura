package providers

import (
	"context"
	"net/http"
	"sakura/internal/gateway"
	"strings"
	"testing"

	"sakura/internal/config"
	"sakura/internal/sakuraruntime"
)

var testConversationHeader = gateway.ConversationIDHeader

const testConversationSession = "sakura_20260101120000_1234567890_1"

func sakuraConversationTransport() *captureTransport {
	return &captureTransport{responseBody: "data: [DONE]\n\n"}
}

func sakuraProfile() config.ProviderProfile {
	return config.ProviderProfile{
		Name:         "sakura",
		CatalogID:    "sakura",
		ProviderKind: config.ProviderKindOpenAICompatible,
		APIKey:       "sk-sakura-test",
		Model:        "muse-spark-1.3-contributor",
	}
}

func requestConversationID(t *testing.T, provider sakuraruntime.Provider, transport *captureTransport, sessionID string) (string, string) {
	t.Helper()
	stream, err := provider.StreamCompletion(context.Background(), sakuraruntime.CompletionRequest{
		Messages:       []sakuraruntime.Message{{Role: sakuraruntime.MessageRoleUser, Content: "hi"}},
		PromptCacheKey: sessionID,
	})
	if err != nil {
		t.Fatalf("StreamCompletion() error = %v", err)
	}
	drainStream(t, stream)
	return transport.request.Header.Get(testConversationHeader), transport.requestBody
}

func TestFactorySendsConversationIDForSakuraEndpoint(t *testing.T) {
	for _, baseURL := range []string{"", gateway.BaseURL, gateway.BaseURL + "/", strings.ToUpper(gateway.BaseURL)} {
		profile := sakuraProfile()
		profile.BaseURL = baseURL
		transport := sakuraConversationTransport()
		provider, err := New(profile, Options{HTTPClient: &http.Client{Transport: transport}})
		if err != nil {
			t.Fatalf("New(%q) error = %v", baseURL, err)
		}
		first, body := requestConversationID(t, provider, transport, testConversationSession)
		if first != testConversationSession {
			t.Fatalf("baseURL %q: header = %q, want the session id", baseURL, first)
		}
		second, _ := requestConversationID(t, provider, transport, testConversationSession)
		if second != testConversationSession {
			t.Fatalf("baseURL %q: second turn header = %q, want the session id", baseURL, second)
		}
		if !strings.Contains(body, `"prompt_cache_key":"`+testConversationSession+`"`) {
			t.Fatalf("baseURL %q: body must carry prompt_cache_key for the sakura endpoint: %s", baseURL, body)
		}
	}
}

func TestFactorySendsDistinctConversationIDsPerSession(t *testing.T) {
	transport := sakuraConversationTransport()
	provider, err := New(sakuraProfile(), Options{HTTPClient: &http.Client{Transport: transport}})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	first, _ := requestConversationID(t, provider, transport, testConversationSession)
	other := "sakura_20260102120000_0987654321_2"
	second, _ := requestConversationID(t, provider, transport, other)
	if first != testConversationSession || second != other {
		t.Fatalf("headers = %q, %q, want the two session ids", first, second)
	}
	if first == second {
		t.Fatalf("two sessions shared conversation id %q", first)
	}
}

func TestFactoryOmitsConversationIDForOtherEndpoints(t *testing.T) {
	for _, baseURL := range []string{
		"https://gateway.example.com/v1/",
		gateway.BaseURL + "/extra",
		strings.TrimSuffix(gateway.BaseURL, "/v1") + ".evil.com/v1",
	} {
		profile := sakuraProfile()
		profile.BaseURL = baseURL
		profile.CatalogID = ""
		transport := sakuraConversationTransport()
		provider, err := New(profile, Options{HTTPClient: &http.Client{Transport: transport}})
		if err != nil {
			t.Fatalf("New(%q) error = %v", baseURL, err)
		}
		got, _ := requestConversationID(t, provider, transport, testConversationSession)
		if got != "" {
			t.Fatalf("baseURL %q: header = %q, want no header", baseURL, got)
		}
	}
}

func TestFactoryOmitsInvalidConversationID(t *testing.T) {
	transport := sakuraConversationTransport()
	provider, err := New(sakuraProfile(), Options{HTTPClient: &http.Client{Transport: transport}})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	for _, sessionID := range []string{"", strings.Repeat("x", 200), " padded ", "with\ttab"} {
		got, _ := requestConversationID(t, provider, transport, sessionID)
		if got != "" {
			t.Fatalf("session id %q produced header %q, want no header", sessionID, got)
		}
	}
}
