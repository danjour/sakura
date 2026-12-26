package tui

import (
	"testing"

	"sakura/internal/config"
	"sakura/internal/providercatalog"
)

func TestLegacyAdHocDescriptorAPIFormatFallback(t *testing.T) {
	empty := providercatalog.Descriptor{ID: "custom-x"}
	if got := providerWizardAPIFormat(empty); got != "" {
		t.Fatalf("providerWizardAPIFormat(empty transport, no formats) = %q, want empty", got)
	}
	withFormats := providercatalog.Descriptor{
		ID:                  "custom-x",
		SupportedAPIFormats: []providercatalog.APIFormat{"first-format", "second-format"},
	}
	if got := providerWizardAPIFormat(withFormats); got != "first-format" {
		t.Fatalf("providerWizardAPIFormat(empty transport, with formats) = %q, want first-format", got)
	}
	openaiCompat := providercatalog.Descriptor{
		ID:                  "custom-x",
		Transport:           providercatalog.TransportOpenAICompatible,
		SupportedAPIFormats: []providercatalog.APIFormat{"first-format"},
	}
	if got := providerWizardAPIFormat(openaiCompat); got != string(providercatalog.APIFormatOpenAIChatCompletions) {
		t.Fatalf("providerWizardAPIFormat(openai-compatible) = %q, want chat-completions", got)
	}
}

func TestLegacyAdHocDescriptorKindDefault(t *testing.T) {
	if got := providerWizardProviderKind(providercatalog.Descriptor{ID: "custom-x"}); got != "" {
		t.Fatalf("providerWizardProviderKind(empty transport) = %q, want empty", got)
	}
	sakura, err := providercatalog.Require(providercatalog.SakuraID)
	if err != nil {
		t.Fatalf("Require(sakura) = %v", err)
	}
	if got := providerWizardProviderKind(sakura); got != config.ProviderKindOpenAICompatible {
		t.Fatalf("providerWizardProviderKind(sakura) = %q, want openai-compatible", got)
	}
}
