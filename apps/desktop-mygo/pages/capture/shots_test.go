package capture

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
	_, h, p, _ := setup(t, false)
	for i, key := range []string{"capture.after", "settingsDesign.captureNaming", "settingsDesign.captureScrolling", "recording", "settingsDesign.captureAI", "shortcuts.title"} {
		label := i18n.T(key)
		if key == "recording" {
			label = captureText("录制", "Recording")
		}
		h.Shots(t, fmt.Sprintf("capture-%d", i), p.View, 1600, func(tt *bindui.Tester) {
			if err := tt.Click(label); err != nil {
				t.Logf("tab %q: %v", label, err)
			}
		})
	}
}
