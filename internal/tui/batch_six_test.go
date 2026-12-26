package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sakura/internal/config"
	"sakura/internal/providermodeldiscovery"
	"sakura/internal/sakuraaccount"
	"sakura/internal/sakuraruntime"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func batchSixKey(m model, code rune, text string) model {
	next, _ := m.Update(tea.KeyPressMsg{Code: code, Text: text})
	return next.(model)
}
func batchSixOpen(m model, command string) model {
	next, _ := m.dispatchCommand(parseCommand(command))
	return next.(model)
}
func TestBatchSixEffortPanelDraftAndScope(t *testing.T) {
	m := batchThreeLiveModel(t)
	m.modelPickerLiveByProvider["sakura"][0].APIModel.Capabilities.Reasoning = true
	m.userConfigPath = filepath.Join(t.TempDir(), "config.json")
	m = batchSixOpen(m, "/effort")
	got := plainRender(t, m.pickerOverlay(120))
	for _, want := range []string{"aceita de baixo a máximo", "automático", "o modelo decide quanto pensar", "muito alto", "máximo", "Ctrl+D padrão", "só nesta sessão"} {
		assertContains(t, got, want)
	}
	m = batchSixKey(m, tea.KeyRight, "")
	assertContains(t, plainRender(t, m.pickerOverlay(120)), "baixo")
	if m.reasoningEffort != "" {
		t.Fatal("draft changed active effort")
	}
	m = batchSixKey(m, tea.KeyEsc, "")
	if m.picker != nil || m.reasoningEffort != "" {
		t.Fatal("cancel did not discard draft")
	}
	m = batchSixOpen(m, "/effort")
	m = batchSixKey(m, tea.KeyRight, "")
	next, _ := m.Update(testKeyAltText("s"))
	m = next.(model)
	if m.picker != nil || m.reasoningEffort != "low" {
		t.Fatalf("session selection: %s", m.reasoningEffort)
	}
	if _, err := os.Stat(m.userConfigPath); !os.IsNotExist(err) {
		t.Fatal("session wrote defaults")
	}
	m = batchSixOpen(m, "/effort")
	m = batchSixKey(m, tea.KeyRight, "")
	next, _ = m.Update(testKeyCtrl('d'))
	m = next.(model)
	data, err := os.ReadFile(m.userConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "medium") {
		t.Fatalf("default not saved: %s", data)
	}
}
func TestBatchSixModelPanelLiveDetails(t *testing.T) {
	m := batchThreeLiveModel(t)
	info := m.modelPickerLiveByProvider["sakura"][0].APIModel
	label := "Muse Spark"
	info.DisplayName = &label
	info.AcceptsBonus = true
	info.Capabilities.Reasoning = true
	info.Capabilities.Tools = true
	m.picker = m.newModelPicker()
	got := plainRender(t, m.pickerOverlay(120))
	for _, want := range []string{"Muse Spark", "R$ 1,65", "saída R$ 5,00", "bônus", "ferramentas", "raciocínio", "nível", "Ctrl+D padrão"} {
		assertContains(t, got, want)
	}
	assertNotContains(t, got, "1. Muse Spark")
	assertNotContains(t, got, "tools")
}
func TestBatchSixUsageModalTabsAndCancel(t *testing.T) {
	m := batchThreeLiveModel(t)
	n := len(m.transcript)
	m = batchSixOpen(m, "/usage")
	if m.picker == nil || len(m.transcript) != n {
		t.Fatal("usage must open modal without appending transcript")
	}
	got := plainRender(t, m.pickerOverlay(120))
	for _, want := range []string{"[Sessão]", "Provedores", "Janela: 1.000.000 tokens"} {
		assertContains(t, got, want)
	}
	m = batchSixKey(m, tea.KeyTab, "")
	assertContains(t, plainRender(t, m.pickerOverlay(120)), "[Provedores]")
	if m.input.Value() != "" {
		t.Fatal("tab leaked into composer")
	}
	m = batchSixKey(m, tea.KeyEsc, "")
	if m.picker != nil {
		t.Fatal("Esc did not close usage")
	}
}

func TestBatchSixNoCatalogFallbackAndPasteIsolation(t *testing.T) {
	m := batchThreeLiveModel(t)
	m.modelPickerLiveByProvider = nil
	m, _ = m.openModelPicker()
	if m.picker == nil || len(m.picker.items) != 0 {
		t.Fatal("Sakura must not invent API models from registry")
	}
	m = batchSixOpen(m, "/effort")
	next, _ := m.Update(tea.PasteMsg{Content: "low"})
	m = next.(model)
	if m.picker.query != "" {
		t.Fatal("paste filtered a slider")
	}
}
func TestEmptySakuraPickerOpensInPanelMode(t *testing.T) {
	m := batchThreeLiveModel(t)
	m.modelPickerLiveByProvider = nil
	m.width = 100
	m.height = 30
	m, _ = m.openModelPicker()
	if m.picker == nil {
		t.Fatal("empty Sakura picker must open")
	}
	if !m.picker.panel {
		t.Fatal("empty Sakura picker must open in panel mode")
	}
	if len(m.picker.items) != 0 {
		t.Fatalf("empty picker items = %d, want 0", len(m.picker.items))
	}
	got := plainRender(t, m.pickerOverlay(100))
	for _, want := range []string{"busque por nome", "Nenhum modelo correspondente", "Tab nível", "Enter usar", "Ctrl+D padrão"} {
		assertContains(t, got, want)
	}
	assertNotContains(t, got, "Enter selecionar")
}

func TestBatchSixPanelsWidthsAndLiveRefresh(t *testing.T) {
	m := batchThreeLiveModel(t)
	m.height = 40
	m.modelPickerLiveByProvider["sakura"][0].APIModel.Capabilities.Reasoning = true
	for _, command := range []string{"/effort", "/model", "/usage"} {
		for _, width := range []int{40, 57, 58, 79, 80, 99, 100, 120} {
			m.width = width
			m = batchSixOpen(m, command)
			rendered := plainRender(t, m.pickerOverlay(width))
			assertRenderedLineWidths(t, rendered, width)
			assertContains(t, rendered, "Esc")
			if strings.Contains(rendered, "NaN") {
				t.Fatal(rendered)
			}
		}
	}
	m = batchSixOpen(m, "/model")
	m = batchSixKey(m, tea.KeyRight, "")
	before := m.picker.effort
	m = m.applyModelPickerModelsDiscovered(modelPickerModelsDiscoveredMsg{profile: "sakura", models: m.modelPickerLiveByProvider["sakura"]})
	if m.picker.effort != before {
		t.Fatal("discovery lost effort draft")
	}
}

func TestBatchSixModelScopeAndEffortRestart(t *testing.T) {
	t.Setenv(config.ActiveProviderEnv, "")
	for _, session := range []bool{true, false} {
		t.Run(strconv.FormatBool(session), func(t *testing.T) {
			m := batchThreeLiveModel(t)
			m.providerProfile.Name = "sakura"
			m.providerProfile.ProviderKind = config.ProviderKindOpenAICompatible
			m.providerProfile.Model = m.modelName
			m.providerProfile.APIKey = "fixture"
			m.userConfigPath = filepath.Join(t.TempDir(), "config.json")
			_, err := config.UpsertProvider(m.userConfigPath, m.providerProfile, true)
			if err != nil {
				t.Fatal(err)
			}
			before, _ := os.ReadFile(m.userConfigPath)
			info := sakuraaccount.ModelInfo{ID: "another-live-model", Capabilities: sakuraaccount.ModelCapabilities{Reasoning: true}}
			m.modelPickerLiveByProvider["sakura"] = append(m.modelPickerLiveByProvider["sakura"], providermodeldiscovery.Model{ID: info.ID, Source: "live", APIModel: &info})
			m.newProvider = func(config.ProviderProfile) (sakuraruntime.Provider, error) { return &fakeProvider{}, nil }
			m = batchSixOpen(m, "/model")
			m.picker.selected = 1
			m = batchSixKey(m, tea.KeyRight, "")
			if session {
				next, _ := m.Update(testKeyAltText("s"))
				m = next.(model)
			} else {
				next, _ := m.Update(testKeyCtrl('d'))
				m = next.(model)
			}
			if m.modelName != info.ID || m.reasoningEffort != "low" || m.picker != nil {
				t.Fatalf("selection failed %s %s", m.modelName, m.reasoningEffort)
			}
			after, _ := os.ReadFile(m.userConfigPath)
			if session {
				var beforeCfg, afterCfg config.FileConfig
				if err := json.Unmarshal(before, &beforeCfg); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(after, &afterCfg); err != nil {
					t.Fatal(err)
				}
				if afterCfg.Providers[0].Model != beforeCfg.Providers[0].Model {
					t.Fatal("session changed persisted default model")
				}
				if len(afterCfg.Preferences.ReasoningEfforts) != len(beforeCfg.Preferences.ReasoningEfforts) {
					t.Fatal("session changed persisted effort defaults")
				}
			}
			if !session {
				var cfg config.FileConfig
				if err := json.Unmarshal(after, &cfg); err != nil {
					t.Fatal(err)
				}
				if cfg.Providers[0].Model != info.ID {
					t.Fatal("default model not saved")
				}
				restarted := newModel(context.Background(), Options{UserConfigPath: m.userConfigPath, ModelName: info.ID, ProviderName: "sakura"})
				if restarted.reasoningEffort != "low" {
					t.Fatal("effort not loaded on restart")
				}
			}
		})
	}
}

func TestBatchSixEffortFailureAndCancelPreserveDefaults(t *testing.T) {
	m := batchThreeLiveModel(t)
	m.modelPickerLiveByProvider["sakura"][0].APIModel.Capabilities.Reasoning = true
	m.userConfigPath = filepath.Join(t.TempDir(), "config.json")
	if _, err := config.SetReasoningEffort(m.userConfigPath, m.effortPreferenceKey(), "high"); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(m.userConfigPath)
	m = batchSixOpen(m, "/effort")
	m = batchSixKey(m, tea.KeyRight, "")
	m = batchSixKey(m, tea.KeyEsc, "")
	after, _ := os.ReadFile(m.userConfigPath)
	if string(before) != string(after) {
		t.Fatal("cancel wrote defaults")
	}
	m.userConfigPath = t.TempDir()
	m = batchSixOpen(m, "/effort")
	m = batchSixKey(m, tea.KeyRight, "")
	next, _ := m.Update(testKeyCtrl('d'))
	m = next.(model)
	assertContains(t, m.transientNotice.text, "falha ao salvar")
	assertNotContains(t, m.transientNotice.text, "Padrão salvo")
}

func TestBatchSixContextBarOnlyUsesSameModelAPIWindow(t *testing.T) {
	m := batchThreeLiveModel(t)
	m = batchSixOpen(m, "/usage")
	event := sakuraruntime.Usage{InputTokens: 1000, OutputTokens: 250}
	receipt := callUsageRow(1, 1, m.modelName, event, *m.apiModel(m.modelName))
	m, _ = m.recordUsageEvent(m.modelName, event, receipt)
	got := plainRender(t, m.pickerOverlay(120))
	assertNotContains(t, got, "fallback/docs")
	assertContains(t, got, "0,1%")
	window := int64(2000)
	m.modelPickerLiveByProvider["sakura"][0].APIModel.ContextLength = &window
	got = plainRender(t, m.pickerOverlay(120))
	assertContains(t, got, "50%")
	m.lastUsageReceipt.meta["model"] = "previous-model"
	assertNotContains(t, plainRender(t, m.pickerOverlay(120)), "Uso da janela")
}

func batchSixUsageText(m model) string {
	m.picker = &commandPicker{kind: pickerUsage}
	return m.usagePanelOverlay(120)
}

func TestBatchSixSearchCanReturnToSessionSelection(t *testing.T) {
	m := batchThreeLiveModel(t)
	m.picker = m.newModelPicker()
	m = batchSixKey(m, 'm', "m")
	m = batchSixKey(m, 's', "s")
	if m.picker == nil || m.picker.query != "ms" {
		t.Fatal("search applied while typing")
	}
	if len(m.picker.items) == 0 {
		t.Fatal("search filtered out every model")
	}
	marked := m.picker.items[m.picker.selected].Value
	m = batchSixKey(m, tea.KeyTab, "")
	if m.picker == nil || m.picker.kind != pickerEffort || m.picker.resume == nil {
		t.Fatal("Tab must open the marked model ladder")
	}
	m = batchSixKey(m, tea.KeyEsc, "")
	if m.picker == nil || m.picker.kind != pickerModel || m.picker.query != "ms" {
		t.Fatalf("Esc must return to palette without discarding search, got %+v", m.picker)
	}
	if item, ok := m.picker.current(); !ok || item.Value != marked {
		t.Fatal("Esc must keep the marked selection")
	}
}
func TestBatchSixSameModelRebuildFailureKeepsPanel(t *testing.T) {
	m := batchThreeLiveModel(t)
	m.providerProfile.Name = "sakura"
	m.providerProfile.ProviderKind = config.ProviderKindOpenAICompatible
	m.newProvider = func(config.ProviderProfile) (sakuraruntime.Provider, error) {
		return nil, fmt.Errorf("fixture rebuild failure")
	}
	m.picker = m.newModelPicker()
	m = batchSixKey(m, tea.KeyEnter, "")
	if m.picker == nil {
		t.Fatal("failed same-model rebuild announced success and closed panel")
	}
	assertContains(t, m.transientNotice.text, "fixture rebuild failure")
}
