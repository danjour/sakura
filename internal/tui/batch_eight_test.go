package tui

import (
	"testing"

	"sakura/internal/agent"
	"sakura/internal/sakuraaccount"
	"sakura/internal/sakuraruntime"
)

func TestBatchEightEffortCopy(t *testing.T) {
	m := batchThreeLiveModel(t)
	m.modelPickerLiveByProvider["sakura"][0].APIModel.Capabilities.Reasoning = true
	m.reasoningEffort = "max"
	m = batchSixOpen(m, "/effort")
	got := plainRender(t, m.pickerOverlay(120))
	assertContains(t, got, "máximo")
	assertContains(t, got, "atual")
	assertNotContains(t, got, "preferência local")
	assertNotContains(t, got, "não confirmado")
}

func TestBatchEightModelPrices(t *testing.T) {
	m := batchThreeLiveModel(t)
	m.modelPickerLiveByProvider["sakura"][0].APIModel.PricingBRL = sakuraaccount.ModelPricing{Currency: "BRL", Input: "6.1285", Output: "31.93", CachedInput: "0.7725"}
	m = batchSixOpen(m, "/model")
	got := plainRender(t, m.pickerOverlay(120))
	assertContains(t, got, "R$ 6,13")
	assertContains(t, got, "saída R$ 31,93")
	assertNotContains(t, got, "Níveis locais")
	assertNotContains(t, got, "não confirmado")
	m.modelPickerLiveByProvider["sakura"][0].APIModel.PricingBRL.Input = ""
	m = batchSixOpen(m, "/model")
	got = plainRender(t, m.pickerOverlay(120))
	assertNotContains(t, got, "R$ 6,13")
	assertContains(t, got, "saída R$ 31,93")
}

func TestBatchEightSessionWindow(t *testing.T) {
	m := batchSixOpen(batchThreeLiveModel(t), "/usage")
	got := plainRender(t, m.pickerOverlay(120))
	assertContains(t, got, "Janela: 1.000.000 tokens")
	assertNotContains(t, got, "fallback/docs")
	n := int64(200000)
	m.modelPickerLiveByProvider["sakura"][0].APIModel.ContextLength = &n
	assertContains(t, plainRender(t, m.pickerOverlay(120)), "Janela: 200.000 tokens")
}

func TestBatchEightOccupancy(t *testing.T) {
	m := batchThreeLiveModel(t)
	m, _ = m.recordUsageEvent(m.modelName, sakuraruntime.Usage{InputTokens: 120000, OutputTokens: 500, CachedInputTokens: 20000}, transcriptRow{})
	m = batchSixOpen(m, "/usage")
	assertContains(t, plainRender(t, m.pickerOverlay(120)), "Uso da janela: 12% (120.000 / 1.000.000)")
	for _, kind := range []string{"missing", "other-model", "zero", "no-window"} {
		t.Run(kind, func(t *testing.T) {
			next := m
			switch kind {
			case "missing":
				next.lastUsageSeen = false
			case "other-model":
				next.modelName = "other"
			case "zero":
				next.lastUsage.InputTokens = 0
			case "no-window":
				next.providerProfile.CatalogID = "other"
			}
			got := plainRender(t, next.pickerOverlay(120))
			assertNotContains(t, got, "Uso da janela:")
			assertNotContains(t, got, "Ocupação:")
			assertNotContains(t, got, "Entrada da última")
		})
	}
}

func TestBatchEightBarePlanMode(t *testing.T) {
	for _, prior := range []agent.PermissionMode{agent.PermissionModeAsk, agent.PermissionModeAuto} {
		t.Run(string(prior), func(t *testing.T) {
			m := batchThreeLiveModel(t)
			m.permissionMode = prior
			m = batchSixOpen(m, "/plan")
			if m.permissionMode != agent.PermissionModePlan {
				t.Fatalf("/plan mode=%s want plan", m.permissionMode)
			}
			m = batchSixOpen(m, "/plan")
			m = batchSixOpen(m, "/plan status")
			if m.permissionMode != agent.PermissionModePlan {
				t.Fatal("repeated plan/status exited plan")
			}
			m = batchSixOpen(m, "/plan off")
			if m.permissionMode != prior {
				t.Fatalf("restored=%s want %s", m.permissionMode, prior)
			}
			m.pending = true
			m = batchSixOpen(m, "/plan")
			if m.permissionMode != prior {
				t.Fatal("mode changed during active turn")
			}
		})
	}
}
