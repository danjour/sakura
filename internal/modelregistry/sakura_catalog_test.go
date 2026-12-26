package modelregistry

import (
	"testing"

	"sakura/internal/providercatalog"
	"sakura/internal/providermodelcatalog"
)

func TestDefaultRegistryMirrorsCuratedSakuraCatalog(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	descriptor, ok := providercatalog.Get(providercatalog.SakuraID)
	if !ok {
		t.Fatal("sakura descriptor missing from catalog")
	}
	curated := providermodelcatalog.Models(descriptor)
	if len(curated) != 14 {
		t.Fatalf("curated Sakura fallback has %d models, want 14", len(curated))
	}
	got := registry.List(ListOptions{IncludeDeprecated: true})
	conversation := got[:0]
	for _, entry := range got {
		if entry.ConversationUsable() {
			conversation = append(conversation, entry)
		}
	}
	if len(conversation) != len(curated) {
		t.Fatalf("registry has %d conversation entries, want %d (the curated Sakura catalog)", len(conversation), len(curated))
	}
	got = conversation
	curatedIDs := map[string]bool{}
	for _, model := range curated {
		curatedIDs[model.ID] = true
	}
	for _, entry := range got {
		if !curatedIDs[entry.ID] {
			t.Fatalf("registry entry %q is not part of the curated Sakura catalog", entry.ID)
		}
		if entry.Provider != ProviderSakura {
			t.Fatalf("registry entry %q provider = %q, want sakura", entry.ID, entry.Provider)
		}
		if entry.APIModel != entry.ID {
			t.Fatalf("registry entry %q api model = %q, want the bare served id", entry.ID, entry.APIModel)
		}
		if entry.ContextLimits.ContextWindow <= 0 {
			t.Fatalf("registry entry %q needs a positive context window, got %#v", entry.ID, entry.ContextLimits)
		}
		if !entry.AllowsProvider(ProviderOpenAICompatible) {
			t.Fatalf("registry entry %q must allow the openai-compatible transport", entry.ID)
		}
	}
	for _, id := range []string{"jev-1.13", "jev-1.14"} {
		if _, ok := registry.Get(id); !ok {
			t.Fatalf("decision model %q must still resolve from the Sakura registry", id)
		}
	}
	for _, banned := range []string{"claude-sonnet-4.5", "gpt-4.1", "gemini-2.5-pro", "gpt-4-turbo"} {
		if _, ok := registry.Get(banned); ok {
			t.Fatalf("legacy model %q must not resolve from the Sakura registry", banned)
		}
	}
}
