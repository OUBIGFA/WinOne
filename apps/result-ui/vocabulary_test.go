package resultui

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"winone/internal/ai"
	"winone/internal/learning"
	"winone/internal/resultwindow"
	"winone/modules/nativeui/bindui"
)

func TestVocabularyWindowLayouts(t *testing.T) {
	for _, tc := range []struct {
		lang, theme   string
		width, height float32
	}{
		{"zh-CN", "light", 420, 540},
		{"en-US", "dark", 320, 300},
		{"en-US", "light", 420, 540},
		{"zh-CN", "dark", 320, 300},
	} {
		t.Run(tc.lang+"-"+tc.theme, func(t *testing.T) {
			c := NewController(nil, resultwindow.Initial{Mode: "translate", Source: "selection", Action: "translate", Language: tc.lang, Theme: tc.theme, VocabularyPath: filepath.Join(t.TempDir(), "book.json")})
			defer c.close()
			var book VocabularyBook
			book.Attach(c)
			p := c.Panel
			p.Busy = false
			p.Actions.Speak = nil
			p.Original = "meadow"
			c.acceptResult(Outcome{Text: "草地，牧场"})
			tt := bindui.NewTester(c.View, tc.width, tc.height)
			defer tt.Close()
			shot := func(name string) {
				t.Helper()
				if dir := os.Getenv("WINONE_VOCABULARY_SHOTS"); dir != "" {
					f, err := os.Create(filepath.Join(dir, tc.lang+"-"+tc.theme+"-"+name+".png"))
					if err != nil {
						t.Fatal(err)
					}
					defer f.Close()
					if err := png.Encode(f, tt.Image()); err != nil {
						t.Fatal(err)
					}
				}
			}
			click := func(label string) {
				t.Helper()
				box, ok := tt.Find(label)
				if !ok || box.X < 4 || box.X+box.W > tc.width-4 || box.Y < 4 || box.Y+box.H > tc.height-4 {
					t.Fatalf("%q outside the window or too close to its edge: %+v", label, box)
				}
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			shot("result")
			click(p.T("加入生词本", "Save to vocabulary"))
			click(p.T("生词本", "Vocabulary"))
			shot("saved")
			click(p.T("复习", "Review"))
			shot("front")
			tt.Key(0, ui.KeySpace)
			shot("back")
			if !p.vocabulary.round.Revealed || !tt.HasText("草地，牧场") {
				t.Fatal(tt.Texts())
			}
			tt.Key(0, ui.Key2)
			if len(book.data.Saved) != 1 || book.data.Saved[0].Reviews != 1 {
				t.Fatal(book.data)
			}
		})
	}
}

func TestVocabularyFromTranslationToReview(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vocabulary.json")
	var b VocabularyBook
	open := func(source, action string) *Controller {
		mode := "translate"
		if source == "quick-assistant" {
			mode = "chat"
		}
		c := NewController(nil, resultwindow.Initial{Mode: mode, Source: source, Action: action, Language: "zh-CN", Theme: "light", VocabularyPath: path})
		t.Cleanup(c.close)
		b.Attach(c)
		c.Panel.Busy = false
		return c
	}
	c := open("selection", "translate")
	c.Panel.Original = "garden"
	c.acceptResult(Outcome{Text: "花园"})
	if len(b.data.History) != 1 {
		t.Fatal(b.data)
	}
	tt := bindui.NewTester(c.View, 420, 660)
	defer tt.Close()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s: %v %v", label, err, tt.Texts())
		}
	}
	click("加入生词本")
	if len(b.data.Saved) != 1 {
		t.Fatal(b.data)
	}
	other := open("capture", "")
	other.Panel.Original = "lake"
	other.acceptResult(Outcome{Text: "湖泊"})
	other.Panel.vocabulary.change(func(v *learning.Vocabulary) { v.SetSaved(*other.Panel.ResultDetails.Translation, true) })
	q := open("quick-assistant", "")
	q.quickRequest = &quickActionRequest{text: "sky", action: resultwindow.SelectionAction{Kind: "translate"}}
	q.acceptReply(Outcome{Text: "天空"}, false)
	if e := q.Panel.Messages[0].Translation; e == nil || e.Word != "sky" || len(b.data.History) != 2 {
		t.Fatal("quick translations must be savable without persisting the draft")
	}
	otherAction := open("selection", "explain")
	otherAction.Panel.Original = "explain"
	otherAction.acceptResult(Outcome{Text: "解释"})
	if otherAction.Panel.ResultDetails.Translation != nil || len(b.data.History) != 2 {
		t.Fatal("non-translation misclassified")
	}
	var spoken []string
	c.Panel.Actions.Speak = func(_, word string, _ bool) { spoken = append(spoken, word) }
	click("生词本")
	click("复习")
	v := c.Panel.vocabulary
	if len(v.round.Cards) != 2 || v.round.Revealed {
		t.Fatal(v.round)
	}
	first := v.round.Cards[0]
	tt.Key(0, ui.KeyR)
	tt.Key(0, ui.KeyS)
	if len(spoken) != 1 || spoken[0] != first.Word || v.round.Cards[0].Word == first.Word {
		t.Fatal("speak or skip failed", spoken, v.round)
	}
	tt.Key(0, ui.KeySpace)
	if !v.round.Revealed || len(spoken) != 2 {
		t.Fatal("reveal", spoken, v.round)
	}
	tt.Key(0, ui.Key1)
	if v.round.Again != 1 || v.round.Revealed || len(v.round.Cards) != 2 {
		t.Fatal(v.round)
	}
	click("看词想义")
	if !tt.HasText(first.Meaning) || tt.HasText(first.Word) {
		t.Fatal("reverse", tt.Texts())
	}
	click("显示答案 (Space)")
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeySpace)
	tt.Key(0, ui.KeyRight)
	if len(v.round.Cards) != 0 || len(v.round.Weak) != 1 {
		t.Fatal(v.round)
	}
	click("重刷不熟词")
	if v.round.Total != 1 || v.round.Cards[0].Word == first.Word {
		t.Fatal(v.round)
	}
	click("揭晓时用微软在线朗读")
	if b.data.AutoSpeak {
		t.Fatal("switch did not change")
	}
	click("历史 2")
	click("清空历史")
	if len(b.data.History) != 0 {
		t.Fatal("history not cleared")
	}
	click("撤销清空")
	click("收藏 2")
	click("garden")
	tt.Key(0, ui.KeyEscape)
	if v.detail != nil || !v.open {
		t.Fatal("entry back lost the list")
	}
	tt.Key(0, ui.KeyEscape)
	if v.open || !tt.HasText("花园") {
		t.Fatal("failed to return to result", tt.Texts())
	}
	saved, err := learning.LoadVocabulary(path)
	if err != nil || len(saved.History) != 2 || len(saved.Saved) != 2 || saved.Saved[0].Reviews != 1 || saved.Saved[1].Reviews != 1 || saved.AutoSpeak {
		t.Fatal(saved, err)
	}
}

func TestVocabularyFailurePreservesTheCard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book")
	c := NewController(nil, resultwindow.Initial{Mode: "translate", VocabularyPath: path})
	defer c.close()
	var b VocabularyBook
	b.Attach(c)
	v := c.Panel.vocabulary
	c.Panel.Actions.Speak = nil
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if v.load() || v.failure == "" {
		t.Fatal("corruption hidden")
	}
	v.record("data", "资料")
	if raw, _ := os.ReadFile(path); string(raw) != "{" {
		t.Fatal("corrupt file overwritten")
	}
	b.path = filepath.Join(path, "child.json")
	b.data.SetSaved(learning.VocabularyEntry{Word: "lake", Meaning: "湖泊"}, true)
	v.start(false)
	v.reveal()
	v.grade(true)
	if !v.round.Revealed || len(v.round.Cards) != 1 || b.data.Saved[0].Reviews != 0 || v.failure == "" {
		t.Fatal("failed save advanced the review", v.round)
	}
}

func TestRetryRendersOneAnswerAndRestoresOnFailure(t *testing.T) {
	for _, source := range []string{"quick-assistant", "selection", "capture"} {
		c := NewController(nil, resultwindow.Initial{Mode: "translate", Source: source, Action: "translate", Language: "en-US"})
		defer c.close()
		p := c.Panel
		p.Busy = false
		p.Original = "Original"
		p.Result = "Previous translation"
		p.Prompt = "Draft"
		p.Messages = []Message{{Role: "user", Text: "Question"}, {Role: "assistant", Text: "Previous reply"}}
		c.history = []ai.Message{{Role: "user", Content: "Question"}, {Role: "assistant", Content: "Previous reply"}}
		tt := bindui.NewTester(c.View, 590, 750)
		defer tt.Close()
		_, epoch := c.begin("chat")
		p.replacingReply = c.hasLastReply()
		c.applyProgress(epoch, Outcome{Text: "Replacement"}, true)
		tt.Update()
		if tt.HasText("Previous reply") || !tt.HasText("Replacement") || strings.Count(strings.Join(tt.Texts(), " "), "Question") != 1 {
			t.Fatal(source, tt.Texts())
		}
		c.completeRequest(epoch, nil, errors.New("offline"))
		tt.Update()
		if !tt.HasText("Previous reply") || tt.HasText("Replacement") || !tt.HasText("offline") || p.Prompt != "Draft" {
			t.Fatal(source, tt.Texts())
		}
		if source == "quick-assistant" {
			continue
		}
		_, epoch = c.begin("translate")
		c.applyProgress(epoch, Outcome{Text: "New translation"}, false)
		tt.Update()
		if tt.HasText("Previous translation") || !tt.HasText("New translation") {
			t.Fatal(tt.Texts())
		}
		c.cancel()
		tt.Update()
		if !tt.HasText("Previous translation") || tt.HasText("New translation") {
			t.Fatal(tt.Texts())
		}
	}
}

func TestWindowGrowthFollowsStreamAndYieldsToUser(t *testing.T) {
	work := selectionRect{-1600, -120, 0, 920}
	start := selectionRect{-900, 360, -420, 840}
	for _, reduce := range []bool{false, true} {
		c := &Controller{}
		var context *ui.Context
		tt := ui.NewTester(func() { context = ui.Current() }, 420, 420)
		tt.SetPreferences(ui.Preferences{ReduceMotion: reduce, TextScale: 1})
		rect := start
		step := func(overflow float32) {
			t.Helper()
			prev := rect
			context.Post(func() { rect = c.growthStep(rect, work, overflow, 144) })
			tt.Frame()
			if rect.Left != start.Left || rect.Right != start.Right || rect.Top < work.Top || rect.Bottom > work.Bottom || rect.Bottom-rect.Top < prev.Bottom-prev.Top {
				t.Fatalf("invalid growth: %+v -> %+v", prev, rect)
			}
		}
		step(120)
		firstTarget := grownBounds(start, work, 120, 144)
		if reduce {
			if rect != firstTarget || c.growth != nil {
				t.Fatal("reduced motion did not settle immediately", rect)
			}
		} else {
			tt.Advance(30 * time.Millisecond)
			step(0)
			if rect == start || rect == firstTarget {
				t.Fatal("no intermediate height", rect)
			}
		}
		step(2000)
		for range 16 {
			step(0)
		}
		if rect.Top != work.Top || rect.Bottom != work.Bottom || c.growth != nil {
			t.Fatal("did not settle at work area", rect)
		}
		if !reduce {
			rect = start
			step(120)
			rect.Top -= 30
			user := rect
			step(0)
			if c.growth != nil || rect != user {
				t.Fatal("manual resize overwritten", rect)
			}
			step(120)
			c.sequence++
			step(0)
			if c.growth != nil || rect != user {
				t.Fatal("canceled reply still growing", rect)
			}
		}
		tt.Close()
	}
}

func TestResultsGrowOnlyWithinMonitorWorkArea(t *testing.T) {
	work := selectionRect{-1600, -120, 0, 920}
	rect := selectionRect{-900, 360, -420, 840}
	if got := grownBounds(rect, work, 0, 144); got != rect {
		t.Fatal(got)
	}
	if got := grownBounds(rect, work, 100.2, 144); got != (selectionRect{-900, 289, -420, 920}) {
		t.Fatal(got)
	}
	if got := grownBounds(rect, work, 5000, 96); got != (selectionRect{-900, -120, -420, 920}) {
		t.Fatal(got)
	}
	for _, mode := range []string{"chat", "translate", "ocr"} {
		initial := resultwindow.Initial{Mode: mode}
		if mode == "chat" {
			initial.Source = "quick-assistant"
		}
		c := NewController(nil, initial)
		defer c.close()
		if c.Panel.Configuration.AutoGrowResults {
			t.Fatal("enabled by default")
		}
		c.Panel.Configuration.AutoGrowResults = true
		_, epoch := c.begin(mode)
		c.applyProgress(epoch, Outcome{Text: strings.Repeat("This is a streamed response. ", 120)}, mode == "chat")
		tt := bindui.NewTester(c.View, 420, 420)
		if !c.growthPending || c.Panel.scroll.MaxY() <= 0 {
			t.Fatal(mode, "missing streamed overflow", c.Panel.scroll.MaxY())
		}
		tt.Close()
	}
}
