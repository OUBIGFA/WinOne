package settings

import (
	"fmt"
	"os"
	"testing"
	"winone/modules/nativeui/bindui"

	"winone/desktopmygo/i18n"
)

// TestShots saves every tab of the page in both themes and two widths
// when WINONE_SHOTS names a folder, for looking at.
func TestShots(t *testing.T) {
	if os.Getenv("WINONE_SHOTS") == "" {
		t.Skip("WINONE_SHOTS is not set")
	}
	f := setup(t)
	h, p := f.h, f.page
	for i, key := range []string{"shell.general", "settingsDesign.startupAndShortcuts", "permission.title", "settingsDesign.profileTransfer", "settingsDesign.aboutAndDiagnostics"} {
		label := i18n.T(key)
		h.Shots(t, fmt.Sprintf("settings-%d", i), p.View, 1600, func(tt *bindui.Tester) {
			if err := tt.Click(label); err != nil {
				t.Logf("tab %q: %v", label, err)
			}
		})
	}
}
