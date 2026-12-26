package cli

import (
	"testing"

	"sakura/internal/config"
	"sakura/internal/providercatalog"
)

func TestLegacyCatalogDescriptorBuildsOpenAICompatibleProfile(t *testing.T) {
	descriptor, err := providercatalog.Require(providercatalog.SakuraID)
	if err != nil {
		t.Fatalf("Require(sakura) = %v", err)
	}
	if got := providerKindForDescriptor(descriptor); got != config.ProviderKindOpenAICompatible {
		t.Fatalf("providerKindForDescriptor(sakura) = %q, want openai-compatible", got)
	}
	if got := firstAPIFormat(descriptor); got != string(providercatalog.APIFormatOpenAIChatCompletions) {
		t.Fatalf("firstAPIFormat(sakura) = %q, want chat-completions", got)
	}
}

func TestLegacyAdHocDescriptorAPIFormatFallback(t *testing.T) {
	empty := providercatalog.Descriptor{ID: "custom-x"}
	if got := firstAPIFormat(empty); got != "" {
		t.Fatalf("firstAPIFormat(empty transport, no formats) = %q, want empty", got)
	}
	withFormats := providercatalog.Descriptor{
		ID:                  "custom-x",
		SupportedAPIFormats: []providercatalog.APIFormat{"first-format", "second-format"},
	}
	if got := firstAPIFormat(withFormats); got != "first-format" {
		t.Fatalf("firstAPIFormat(empty transport, with formats) = %q, want first-format", got)
	}
	openaiCompat := providercatalog.Descriptor{
		ID:                  "custom-x",
		Transport:           providercatalog.TransportOpenAICompatible,
		SupportedAPIFormats: []providercatalog.APIFormat{"first-format"},
	}
	if got := firstAPIFormat(openaiCompat); got != string(providercatalog.APIFormatOpenAIChatCompletions) {
		t.Fatalf("firstAPIFormat(openai-compatible) = %q, want chat-completions", got)
	}
}

func TestLegacyAdHocDescriptorKindDefault(t *testing.T) {
	if got := providerKindForDescriptor(providercatalog.Descriptor{ID: "custom-x"}); got != "" {
		t.Fatalf("providerKindForDescriptor(empty transport) = %q, want empty", got)
	}
}
