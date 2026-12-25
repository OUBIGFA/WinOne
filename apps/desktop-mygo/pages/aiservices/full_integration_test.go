package aiservices

import (
	"fmt"
	"os"
	"testing"
	"time"
	"winone/modules/nativeui/bindui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/i18n"
)

func TestModelSettingsHoverShowsOneSpecificTooltip(t *testing.T) {
	_, h, p, _ := setup(t)
	pr := p.draft.Value.find("one")
	tt := bindui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(60, 16)).Children(func() {
			p.editor.models.list(pr, pr.available(), false, false, true)
		})
	}, float32(720), float32(620))
	settle(h, tt)
	label := i18n.T("ai.editModelSettings", "name", "gpt-a")
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("missing model settings action %q", label)
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(time.Second)
	count := 0
	for _, text := range tt.Texts() {
		if text == label || text == i18n.T("ai.modelSettings") {
			count++
		}
	}
	// Texts also includes the button's accessible label: one label and one tip.
	if count != 2 {
		t.Fatalf("expected one specific tooltip, got %d: %q", count, tt.Texts())
	}
}

// The request-name and equivalent-model fields must expose real translated
// labels, rather than leaking a dynamically constructed translation key.
func TestModelRequestFieldsUseTranslatedLabels(t *testing.T) {
	for _, tc := range []struct {
		locale string
		labels []string
	}{
		{i18n.Chinese, []string{"发送给供应商的模型 ID", "同类模型 ID"}},
		{i18n.English, []string{"Model ID sent to provider", "Equivalent model ID"}},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			_, h, p, tt := setup(t)
			i18n.SetLocale(tc.locale)
			defer i18n.SetLocale(i18n.Chinese)
			p.editor.models.editing = "gpt-a"
			p.editor.models.settingsTab = 2
			settle(h, tt)
			for _, label := range tc.labels {
				if !tt.HasText(label) {
					t.Errorf("missing translated model request field %q", label)
				}
			}
		})
	}
}

func TestModelPriceEditorAddsAndRemovesEveryTier(t *testing.T) {
	_, h, p, tt := setup(t)
	m := p.editor.models
	m.editing = "gpt-a"
	m.settingsTab = 3
	settle(h, tt)
	for range 2 {
		if err := tt.Click(i18n.T("aiComplete.addPriceTier")); err != nil {
			t.Fatal(err)
		}
		settle(h, tt)
	}
	price := p.draft.Value.find("one").ModelMetadata["gpt-a"].Value.Price
	if price == nil || len(price.Value.Tiers) != 2 {
		t.Fatal("price tiers were not added")
	}
	if err := tt.Click(i18n.T("aiComplete.removePriceTier", "number", 1)); err != nil {
		t.Fatal(err)
	}
	settle(h, tt)
	price = p.draft.Value.find("one").ModelMetadata["gpt-a"].Value.Price
	if len(price.Value.Tiers) != 1 {
		t.Fatal("removed tier did not leave the other tier intact")
	}
}

func TestClaudeRunModeIsAvailableInItsProviderAndStaysUnsaved(t *testing.T) {
	f, h, p, _ := setup(t)
	pr := p.draft.Value.find("one")
	pr.AuthMode = "account"
	pr.Agent = "claude"
	e := p.editor
	e.optionsOpen, e.preferenceTab = true, 1
	tt := bindui.NewTester(func() { ui.Column().Style(s.Width(s.Fill)).Children(func() { e.View(pr, pr) }) }, float32(900), float32(1800))
	settle(h, tt)
	if err := tt.Click("claude -p"); err != nil {
		t.Fatal(err)
	}
	settle(h, tt)
	if !p.draft.Value.settings().ClaudePrintMode || len(f.saves) > 0 {
		t.Fatal("mode did not stay in the shared unsaved settings")
	}
}

func TestModelListEmptySpaceDoesNotClaimToResize(t *testing.T) {
	_, h, p, _ := setup(t)
	pr := p.draft.Value.find("one")
	tt := bindui.NewTester(func() { p.editor.models.list(pr, pr.available(), false, false, true) }, float32(720), float32(620))
	settle(h, tt)
	tt.MoveTo(ui.Point{X: 300, Y: 300})
	tt.Advance(time.Second)
	count := 0
	for _, text := range tt.Texts() {
		if text == i18n.T("ai.resizeModelList") {
			count++
		}
	}
	if count != 1 {
		t.Fatal("list body shows the resize handle's tooltip")
	}
}

func TestCompleteModelSettingsShots(t *testing.T) {
	if os.Getenv("WINONE_SHOTS") == "" {
		t.Skip("explicit visual inspection")
	}
	_, h, p, _ := setup(t)
	pr := p.draft.Value.find("one")
	for _, locale := range []string{i18n.Chinese, i18n.English} {
		i18n.SetLocale(locale)
		for tab := 0; tab < 4; tab++ {
			p.editor.models.settingsTab = tab
			p.editor.models.editing = "gpt-a"
			h.Shots(t, fmt.Sprintf("model-%s-%d", locale, tab), func() { p.editor.models.settings(pr, false) }, 900, nil)
		}
	}
	i18n.SetLocale(i18n.Chinese)
}
