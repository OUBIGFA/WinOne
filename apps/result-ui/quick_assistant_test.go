package resultui

import (
	"testing"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
	"winone/internal/resultwindow"
)

func TestQuickAssistantStartsWithChatAndSharedActions(t *testing.T) {
	c := NewController(nil, resultwindow.Initial{Mode: "chat", Source: "quick-assistant", Language: "zh-CN", Theme: "light"})
	if c.Panel.Pinned {
		t.Fatal("quick assistant must not start pinned by default")
	}
	c.Panel.Busy = false
	tt := bindui.NewTester(c.Panel.View, float32(520), float32(600))
	if _, ok := tt.Find("输入消息"); !ok {
		t.Fatal("assistant must open as a chat composer")
	}
	for _, label := range []string{"翻译", "解释", "总结", "润色", "代码"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("missing shared action %s", label)
		}
	}
	if c.Panel.Result != "" || len(c.seed()) != 0 {
		t.Fatal("empty chat must not contain capture results")
	}
}

func TestQuickActionsClearComposerInput(t *testing.T) {
	custom := resultwindow.SelectionAction{
		ID:      "custom-check",
		Name:    "自定义检查",
		Icon:    "polish",
		Kind:    "ai",
		Prompt:  "Check the supplied text.",
		Enabled: true,
	}
	actions := append(resultwindow.DefaultSelectionActions(), custom)
	c := NewController(&Client{Parent: windows.InvalidHandle}, resultwindow.Initial{
		Mode:     "chat",
		Source:   "quick-assistant",
		Language: "zh-CN",
		Theme:    "light",
		Actions:  actions,
	})
	// Cancel the controller context so background RPC calls exit without needing a native window.
	c.close()
	c.Panel.Busy = false
	tt := bindui.NewTester(c.Panel.View, float32(520), float32(600))

	cases := []struct {
		label      string
		actionID   string
		input      string
		expectText string
		isStudy    bool
	}{
		{label: "翻译", actionID: "translate", input: "Hello world", expectText: "Hello world"},
		{label: "学习", actionID: "learn", input: "sustainable", expectText: "sustainable", isStudy: true},
		{label: "解释", actionID: "explain", input: "   \n", expectText: "sustainable"},
		{label: "总结", actionID: "summarize", input: "Long paragraph", expectText: "Long paragraph"},
		{label: "润色", actionID: "polish", input: "Rough draft", expectText: "Rough draft"},
		{label: "代码", actionID: "code", input: "func main() {}", expectText: "func main() {}"},
		{label: "自定义检查", actionID: "custom-check", input: "Custom content", expectText: "Custom content"},
	}

	for _, tc := range cases {
		c.Panel.Busy = false
		c.Panel.Prompt = tc.input
		tt.Update()
		if err := tt.Click(tc.label); err != nil {
			t.Fatalf("click %s: %v", tc.label, err)
		}
		if c.Panel.Prompt != "" {
			t.Fatalf("%s retained composer input: %q", tc.label, c.Panel.Prompt)
		}
		if c.quickInput != tc.expectText {
			t.Fatalf("%s quickInput = %q, want %q", tc.label, c.quickInput, tc.expectText)
		}
		if c.quickRequest == nil || c.quickRequest.action.ID != tc.actionID || c.quickRequest.text != tc.expectText {
			t.Fatalf("%s quickRequest = %+v, want action %s text %q", tc.label, c.quickRequest, tc.actionID, tc.expectText)
		}
		if tc.isStudy && (c.Panel.Study == nil || c.Panel.Study.Text != tc.expectText) {
			t.Fatalf("%s did not start study for %q", tc.label, tc.expectText)
		}
	}

	c.Panel.Busy = false
	if err := tt.Click("输入消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("draft before translate")
	if err := tt.Click("翻译"); err != nil {
		t.Fatal(err)
	}
	if c.Panel.Prompt != "" {
		t.Fatalf("translate did not clear typed draft: %q", c.Panel.Prompt)
	}
	if err := tt.Click("输入消息"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Ctrl, ui.KeyZ)
	if c.Panel.Prompt != "" {
		t.Fatalf("undo resurrected cleared quick-action input: %q", c.Panel.Prompt)
	}
}
