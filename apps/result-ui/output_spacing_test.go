package resultui

import (
	"testing"

	"winone/modules/nativeui/bindui"
)

func TestMixedOutputActions(t *testing.T) {
	const raw, spaced = "用WinOne处理1080p视频，共3集", "用 WinOne 处理 1080p 视频，共 3 集"
	for _, tc := range []struct{ source, mode, copyLabel, speechLabel string }{
		{"capture", "translate", "复制译文", "朗读译文"},
		{"selection", "explain", "复制结果", "朗读结果"},
		{"quick-assistant", "chat", "复制回复", "朗读回复"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			p := NewPanel(tc.mode, "zh-CN", "light")
			p.Source, p.Original, p.Result = tc.source, "原文ABC", raw
			if p.Source == "quick-assistant" {
				p.Messages = []Message{{Role: "user", Text: "输入ABC"}, {Role: "assistant", Text: raw}}
			}
			var copied, spoken string
			p.Actions.Copy = func(text string) { copied = text }
			p.Actions.Speak = func(_ string, text string, _ bool) { spoken = text }
			tt := bindui.NewTester(p.View, 720, 800)
			if err := tt.Click(tc.copyLabel); err != nil {
				t.Fatal(err)
			}
			if err := tt.Click(tc.speechLabel); err != nil {
				t.Fatal(err)
			}
			if copied != spaced || spoken != spaced || !tt.HasText(spaced) {
				t.Fatalf("copied %q, speech %q, rendered %q", copied, spoken, tt.Texts())
			}
			if p.Result != raw || p.Original != "原文ABC" {
				t.Fatal("formatting changed the request context")
			}
			switch p.Source {
			case "capture":
				if err := tt.Click("复制原文"); err != nil || copied != "原文ABC" {
					t.Fatalf("copied source %q, %v", copied, err)
				}
			case "quick-assistant":
				if !tt.HasText("输入ABC") || p.Messages[1].Text != raw {
					t.Fatal("input or reply changed")
				}
			}
		})
	}
}

func TestMixedOutputStream(t *testing.T) {
	p := NewPanel("translate", "zh-CN", "dark")
	p.Source, p.Busy = "selection", true
	p.ResultPending = &Message{Text: "用AI", State: "running"}
	p.Pending = &Message{Text: "第2", State: "running"}
	var copied string
	p.Actions.Copy = func(text string) { copied = text }
	tt := bindui.NewTester(p.View, 700, 850)
	check := func(action, want string) {
		t.Helper()
		if err := tt.Click(action); err != nil || copied != want || !tt.HasText(want) {
			t.Fatalf("%s: copied %q, want %q, error %v, rendered %q", action, copied, want, err, tt.Texts())
		}
	}
	check("复制结果", "用 AI")
	check("复制回复", "第 2")
	p.ResultPending.Text += "分析3次"
	p.Pending.Text += "组CPU"
	tt.Update()
	check("复制结果", "用 AI 分析 3 次")
	check("复制回复", "第 2 组 CPU")
	var spacing outputSpacing
	for _, suffix := range []string{"", ")"} {
		if got := spacing.display("请用[示例API](https://x/中文1"+suffix, suffix == ""); got != "请用[示例 API](https://x/中文1"+suffix {
			t.Errorf("streamed link %q", got)
		}
	}
}

func TestMixedOutputKeepsRecognizedSource(t *testing.T) {
	const source = "原文ABC第2行"
	p := NewPanel("ocr", "zh-CN", "light")
	p.Source, p.Original, p.Result = "capture", source, "识别结果ABC第2行"
	var copied string
	p.Actions.Copy = func(text string) { copied = text }
	tt := bindui.NewTester(p.View, 720, 800)
	if err := tt.Click("复制原文"); err != nil || copied != source || !tt.HasText(p.Result) {
		t.Fatalf("OCR source %q, copy error %v, rendered %q", copied, err, tt.Texts())
	}
}

func TestOutputSpacingPreservesMarkdown(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"用**AI**处理3个[中文API](https://x/中文1)版本", "用 **AI** 处理 3 个[中文 API](https://x/中文1) 版本"},
		{"请看`中文1`示例", "请看 `中文1` 示例"},
		{"第1行\r\n> 第2行\r\n> 测试ABC", "第 1 行\r\n> 第 2 行\r\n> 测试 ABC"},
		{"链接https://example.com/a?q=中文1，邮箱user@example.com", "链接 https://example.com/a?q=中文1，邮箱 user@example.com"},
		{"用AI写\n\n```go\nvar 中文1 = 2\n```", "用 AI 写\n\n```go\nvar 中文1 = 2\n```"},
		{"**第2个 *API接口* 名称**", "**第 2 个 *API 接口* 名称**"},
		{"中文  ABC\t第3项，版本v1.2.3", "中文  ABC\t第 3 项，版本 v1.2.3"},
		{"用&#65;解决2个问题", "用 &#65; 解决 2 个问题"},
		{"使用C++开发", "使用 C++ 开发"},
		{"1<数值<10且结果>0", "1 < 数值 < 10 且结果 > 0"},
		{"第1行\n\n| 版本 | 说明 |\n| --- | --- |\n| v2版本 | 运行3次 |", "第 1 行\n\n| 版本 | 说明 |\n| --- | --- |\n| v2 版本 | 运行 3 次 |"},
		{"请用[示例API][链接1]测试2次\n\n[链接1]: https://x/中文1", "请用[示例 API][链接1] 测试 2 次\n\n[链接1]: https://x/中文1"},
		{"[示例API][]\n\n[示例API]: https://x/中文1", "[示例API][]\n\n[示例API]: https://x/中文1"},
		{"中文:测试·内容", "中文: 测试·内容"},
		{"plain English 123", "plain English 123"},
	} {
		if got := spaceOutput(tc.raw, false); got != tc.want || spaceOutput(got, false) != got {
			t.Errorf("spacing %q = %q, want %q, repeated %q", tc.raw, got, tc.want, spaceOutput(got, false))
		}
	}
}
