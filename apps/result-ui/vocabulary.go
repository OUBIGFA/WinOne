package resultui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"winone/internal/learning"
	"winone/internal/settings"
	"winone/modules/nativeui/bindui"
)

// All controllers of one Host live on the same MyGo UI thread. Keep one
// authoritative book and independent filters and review queues per window.
type VocabularyBook struct {
	path    string
	data    learning.Vocabulary
	windows map[*vocabularyView]struct{}
}

type vocabularyView struct {
	book                         *VocabularyBook
	controller                   *Controller
	open, exporting              bool
	tab                          int
	queries                      [3]string
	page                         int
	unmastered, shuffle, reverse bool
	round                        learning.Review
	detail                       *learning.VocabularyEntry
	undoHistory                  []learning.VocabularyEntry
	failure                      string
}

func (b *VocabularyBook) Attach(c *Controller) {
	if c.Initial.VocabularyPath == "" || c.Initial.Mode != "translate" && c.Initial.Source != "quick-assistant" {
		return
	}
	if b.windows == nil {
		b.windows = make(map[*vocabularyView]struct{})
	}
	v := &vocabularyView{book: b, controller: c}
	b.windows[v] = struct{}{}
	c.Panel.vocabulary = v
}

func (c *Controller) ExportingVocabulary() bool {
	return c.Panel.vocabulary != nil && c.Panel.vocabulary.exporting
}

func (v *vocabularyView) load() bool {
	if v.book.path != "" {
		return true
	}
	path := v.controller.Initial.VocabularyPath
	data, err := learning.LoadVocabulary(path)
	if err != nil {
		v.fail(v.controller.Panel.T("无法读取生词本", "Cannot load vocabulary"), err)
		return false
	}
	v.book.path, v.book.data = path, data
	v.failure = ""
	return true
}

func (v *vocabularyView) fail(action string, err error) {
	v.failure = fmt.Sprintf("%s · %v", action, err)
	if !v.open {
		v.controller.Panel.Error = v.failure
	}
}

// Publish a change only after the atomic write succeeds. In particular a
// failed grade must leave the same card on screen for another attempt.
func (v *vocabularyView) change(edit func(*learning.Vocabulary)) bool {
	if !v.load() {
		return false
	}
	b := v.book
	next := b.data
	next.Saved = slices.Clone(next.Saved)
	next.History = slices.Clone(next.History)
	edit(&next)
	if err := next.Save(b.path); err != nil {
		v.fail(v.controller.Panel.T("无法保存生词本", "Cannot save vocabulary"), err)
		return false
	}
	b.data = next
	v.failure = ""
	for other := range b.windows {
		other.round.Refresh(next)
		if other != v {
			other.controller.RefreshView()
		}
	}
	return true
}

func (v *vocabularyView) record(word, meaning string) *learning.VocabularyEntry {
	e := learning.VocabularyEntry{Word: strings.TrimSpace(word), Meaning: strings.TrimSpace(meaning), Lang: "auto"}
	if e.Word == "" || e.Meaning == "" {
		return nil
	}
	// Quick never restores message content from an earlier window. Only
	// explicitly saved entries are shared outside that window.
	if v.controller.Initial.Source == "quick-assistant" {
		v.load()
	} else {
		v.change(func(book *learning.Vocabulary) { book.Record(e) })
	}
	return &e
}

func (c *Controller) translationResult() bool {
	if c.Panel.Mode != "translate" {
		return false
	}
	if c.Initial.Source != "selection" {
		return true
	}
	for _, action := range c.selectionActions() {
		if action.ID == c.Panel.Action {
			return action.Kind == "translate"
		}
	}
	return false
}

func (p *Panel) saveWordButton(entry *learning.VocabularyEntry) {
	v := p.vocabulary
	if v == nil || entry == nil {
		return
	}
	saved := v.book.data.Index(entry.Word) >= 0
	icon, label := "plus", p.T("加入生词本", "Save to vocabulary")
	if saved {
		icon, label = "check", p.T("移出生词本", "Remove from vocabulary")
	}
	iconButton(icon, label, false).OnClick(bindui.Action(func() {
		v.change(func(b *learning.Vocabulary) { b.SetSaved(*entry, !saved) })
	}))
}

func (v *vocabularyView) show() {
	v.load()
	v.open = true
	v.detail = nil
}

func (v *vocabularyView) stop() {
	if v.controller.Panel.SpeechKey == "vocabulary" {
		v.controller.stopSpeech()
	}
}

func (v *vocabularyView) back() {
	v.stop()
	if v.detail != nil {
		v.detail = nil
		return
	}
	v.open = false
	v.undoHistory = nil
}

func (v *vocabularyView) start(weak bool) {
	v.stop()
	v.round.Start(v.book.data, v.unmastered, v.shuffle, weak)
}

func (v *vocabularyView) speak() {
	if len(v.round.Cards) == 0 {
		return
	}
	p := v.controller.Panel
	if p.Actions.Speak != nil {
		p.Actions.Speak("vocabulary", v.round.Cards[0].Word, false)
	}
}

func (v *vocabularyView) reveal() {
	v.round.Revealed = true
	if v.book.data.AutoSpeak && v.controller.Panel.SpeechKey != "vocabulary" {
		v.speak()
	}
}

func (v *vocabularyView) grade(known bool) {
	if !v.round.Revealed || len(v.round.Cards) == 0 {
		return
	}
	if known {
		word := v.round.Cards[0].Word
		if !v.change(func(b *learning.Vocabulary) { b.Remember(word) }) {
			return
		}
	}
	v.stop()
	v.round.Grade(known)
}

func (v *vocabularyView) export(ext string) {
	if v.exporting {
		return
	}
	c := v.controller
	title := c.Panel.T("导出生词本", "Export vocabulary")
	book := v.book.data
	v.exporting = true
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: c.Window, Title: title, DefaultPath: "WinOne." + ext, Filters: []mygo.FileFilter{{Name: strings.ToUpper(ext), Extensions: []string{ext}}}})
		if err == nil && path != "" {
			if filepath.Ext(path) == "" {
				path += "." + ext
			}
			if strings.EqualFold(filepath.Clean(path), filepath.Clean(c.Initial.VocabularyPath)) {
				err = fmt.Errorf("%s", c.Panel.T("请选择其他文件", "Choose a different file"))
			} else {
				err = settings.WriteAtomic(path, []byte(book.Export(ext)))
			}
		}
		c.update(func() {
			v.exporting = false
			if err != nil {
				v.fail(c.Panel.T("导出失败", "Export failed"), err)
				return
			}
			if path != "" {
				v.failure = ""
				c.Panel.setNotice(c.Panel.T("已导出", "Exported"))
			}
		})
	}()
}
