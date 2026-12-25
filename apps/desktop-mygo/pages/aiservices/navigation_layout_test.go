package aiservices

import (
	"testing"
	"winone/modules/nativeui/bindui"

	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
)

// Result preferences share Home; plugins precede the local gateway.
func TestAINavigationKeepsFiveTasks(t *testing.T) {
	_, h, p, _ := setup(t)
	for _, locale := range []string{i18n.Chinese, i18n.English} {
		i18n.SetLocale(locale)
		p.switchTab(tabHome)
		tt := bindui.NewTester(p.upstreamNavigation, float32(880), float32(420))
		settle(h, tt)
		for _, label := range []string{homeT("home"), i18n.T("ai.customProviders"), i18n.T("ai.addProvidersTab"), pluginT("title"), i18n.T("gateway.title")} {
			if !tt.HasText(label) {
				t.Errorf("primary navigation is missing %s", label)
			}
		}
		if tt.HasText(homeT("preferences")) {
			t.Error("result preferences still have a separate navigation entry")
		}
		for _, label := range []string{"Sessions", "Library", "Routing", "Routing groups", "Usage", "Masking"} {
			if tt.HasText(upstreamT(label)) {
				t.Errorf("secondary or removed entry on primary navigation: %s", label)
			}
		}
		if err := tt.Click(i18n.T("gateway.title")); err != nil {
			t.Fatal(err)
		}
		settle(h, tt)
		if p.tab != tabGateway {
			t.Fatal("Gateway did not open")
		}
	}
	i18n.SetLocale(i18n.Chinese)
}

func TestAIPageUsesSharedSettingsWidth(t *testing.T) {
	_, h, p, _ := setup(t)
	p.switchTab(tabHome)
	for _, width := range []int{560, 1400} {
		tt := bindui.NewTester(p.View, float32(width), float32(1200))
		settle(h, tt)
		first, ok := tt.Find(homeT("home"))
		if !ok {
			t.Fatal("missing navigation")
		}
		want := float32(0)
		if width > kit.PageWidth {
			want = float32(width-kit.PageWidth) / 2
		}
		if first.X < want || first.X > want+20 {
			t.Fatalf("width %d: navigation starts at %v, shared column at %v", width, first.X, want)
		}
	}
}

func TestProviderActionsFitNarrowContentInBothLanguages(t *testing.T) {
	defer i18n.SetLocale(i18n.Chinese)
	_, h, p, _ := setup(t)
	p.switchTab(tabCustom)
	for _, locale := range []string{i18n.Chinese, i18n.English} {
		i18n.SetLocale(locale)
		for _, width := range []int{420, 560, 880} {
			tt := bindui.NewTester(p.View, float32(width), float32(1200))
			settle(h, tt)
			for _, key := range []string{"aiExperience.add", "aiExperience.presets", "aiBulkProviders.open"} {
				button, ok := tt.AccessNamed(i18n.T(key))
				if !ok || !button.Focusable || button.Bounds.X < 0 || button.Bounds.X+button.Bounds.W > float32(width) {
					t.Errorf("%s width=%d: %s is clipped: %+v", locale, width, key, button.Bounds)
				}
			}
		}
	}
}
