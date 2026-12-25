//go:build windows

package ui

import (
	"github.com/egoist/mygo/style"
	"testing"
)

func TestWinOneStandardCopyReadsSelectableParagraphs(t *testing.T) {
	var start, end float32
	tt := NewTester(func() {
		// Use the actual caret positions: MyGo's Windows font metrics changed.
		start, _, _ = Current().ShapeText("Before selected", style.Of(), 0).Caret(len("Before "))
		end, _, _ = Current().ShapeText("second after", style.Of(), 0).Caret(len("second"))
		Column().Selectable().Style(style.Padding(12), style.Gap(8)).Children(func() {
			Text("Before selected")
			Text("second after")
		})
	}, 320, 160)
	a, _ := tt.Find("Before selected")
	b, _ := tt.Find("second after")
	tt.Drag(Point{X: a.X + start, Y: a.Y + a.H/2}, Point{X: b.X + end, Y: b.Y + b.H/2})
	tt.SetClipboard("original clipboard")
	tt.Key(Ctrl, KeyInsert)
	if got := tt.Clipboard(); got != "selected\nsecond" {
		t.Fatalf("standard copy lost the actual multiline selection: %q", got)
	}
	tt.SetClipboard("check existing shortcut")
	tt.Key(Ctrl, KeyC)
	if got := tt.Clipboard(); got != "selected\nsecond" {
		t.Fatalf("existing copy shortcut regressed: %q", got)
	}
}

func TestWinOneStandardCopyKeepsInputAndPasswordProtection(t *testing.T) {
	for _, password := range []bool{false, true} {
		text := "selection input"
		tt := NewTester(func() {
			input := TextInput(NewSignal(text))
			input.Label("Input")
			if password {
				input.Password(true)
			}
		}, 320, 90)
		if err := tt.Click("Input"); err != nil {
			t.Fatal(err)
		}
		tt.Key(Ctrl, KeyA)
		tt.SetClipboard("original clipboard")
		tt.Key(Ctrl, KeyInsert)
		want := "selection input"
		if password {
			want = "original clipboard"
		}
		if got := tt.Clipboard(); got != want || text != "selection input" {
			t.Fatalf("password=%v: copied %q, input=%q", password, got, text)
		}
		tt.Key(0, KeyLeft)
		tt.SetClipboard("no selection")
		tt.Key(Ctrl, KeyInsert)
		if got := tt.Clipboard(); got != "no selection" {
			t.Fatalf("caret copied unselected text: %q", got)
		}
	}
}
