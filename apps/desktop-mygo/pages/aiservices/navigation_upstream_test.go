package aiservices

import (
	"testing"
	"winone/desktopmygo/testhost"
	"winone/modules/nativeui/bindui"
)

// An imported full-version configuration cannot add retired navigation or
// launch its old plugin/routing RPCs. The fake rejects every unhandled call.
func TestRemovedSettingsDoNotAddNavigation(t *testing.T) {
	f := newFakeAI(t)
	f.configuration["routingEnabled"] = true
	f.configuration["magpieSettings"] = map[string]any{"builtinPreset": "all", "builtinPlugins": map[string]any{"routing": map[string]any{"enabled": true}, "usage": map[string]any{"enabled": true}}, "redactModel": true}
	h := testhost.New(t, f.handle)
	p := newPage(h.Env)
	t.Cleanup(p.Close)
	tt := bindui.NewTester(p.upstreamNavigation, float32(1000), float32(400))
	settle(h, tt)
	for _, label := range []string{"Sessions", "Library", "Routing", "Routing groups", "Usage", "Masking"} {
		if tt.HasText(upstreamT(label)) {
			t.Errorf("retired service returned: %s", label)
		}
	}
}
