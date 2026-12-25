package kit

import (
	"testing"
	"time"
	"winone/modules/nativeui/bindui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/desktopmygo/i18n"
)

func TestUnresolvedWarningReturnsAfterTemporaryDismissal(t *testing.T) {
	for _, show := range []func(){
		func() { Notice(Caution, "", "Still unresolved", nil) },
		func() { InlineError("Still unresolved") },
	} {
		tt := bindui.NewTester(show, float32(560), float32(250))
		if err := tt.Click(i18n.T("notices.dismiss")); err != nil {
			t.Fatal(err)
		}
		tt.Update()
		if tt.HasText("Still unresolved") {
			t.Fatal("dismiss did not temporarily close the warning")
		}
		tt.Advance(6 * time.Second)
		if !tt.HasText("Still unresolved") {
			t.Fatal("unresolved warning was permanently hidden")
		}
	}
}

func TestNoticesDismissOnlyTheirCurrentContentAndNewMessagesReturn(t *testing.T) {
	defer i18n.SetLocale(i18n.Chinese)
	for _, locale := range []string{i18n.Chinese, i18n.English} {
		i18n.SetLocale(locale)
		for _, tone := range []Tone{Info, Failure, Caution} {
			message := "Current warning"
			invalid := true
			actions := 0
			tt := bindui.NewTester(func() {
				c := ui.Current()
				c.SetTheme(Theme(c.Preferences(), false))
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					Notice(tone, "Notice", message, nil)

					ui.Button("Protected action").Disabled(invalid).OnClick(bindui.Action(func() {
						actions++
					}))
				})
			}, float32(560), float32(400))
			if err := tt.Click(i18n.T("notices.dismiss")); err != nil {
				t.Fatal(err)
			}
			for range 5 {
				tt.Update()
			}
			if tt.HasText(message) || !invalid {
				t.Fatal("dismiss reappeared or removed validation")
			}
			_ = tt.Click("Protected action")
			tt.Update()
			if actions != 0 {
				t.Fatal("closing a warning enabled its protected action")
			}
			message = "New warning"
			tt.Update()
			if !tt.HasText(message) {
				t.Fatal("new content stayed dismissed")
			}
		}
	}
}
func TestInlineErrorKeyboardCloseDoesNotClearTheUnderlyingFailure(t *testing.T) {
	failure := "Invalid form value"
	saves := 0
	tt := bindui.NewTester(func() {
		ui.Column().Children(func() {
			InlineError(failure)

			ui.Button("Save").Disabled(failure != "").OnClick(bindui.Action(func() {
				saves++
			}))
		})
	}, float32(560), float32(250))
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyEnter)
	for range 3 {
		tt.Update()
	}
	if tt.HasText(failure) || failure == "" {
		t.Fatal("keyboard dismissal mutated validation or failed to close")
	}
	_ = tt.Click("Save")
	tt.Update()
	if saves != 0 {
		t.Fatal("dismissed error no longer blocks Save")
	}
}
func TestToastHasAnExplicitCloseBeforeItsTimeoutAndPreservesActions(t *testing.T) {
	emit := true
	actions := 0
	tt := bindui.NewTester(func() {
		c := ui.Current()
		if emit {
			c.AddToast(ui.Toast{Title: "Notification", Timeout: time.Minute, Action: "Undo", OnAction: func() { actions++ }})
			emit = false
		}
		Toasts(0)
	}, float32(560), float32(400))
	if !tt.HasText("Notification") || !tt.HasText("Undo") {
		t.Fatal("native toast or action missing")
	}
	if err := tt.Click(i18n.T("notices.closeToast")); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		tt.Update()
	}
	if tt.HasText("Notification") || actions != 0 {
		t.Fatal("manual close waited for timeout or ran Undo")
	}
}

func TestNoticeDismissalSurvivesASiblingDisappearing(t *testing.T) {
	defer i18n.SetLocale(i18n.Chinese)
	for _, locale := range []string{i18n.Chinese, i18n.English} {
		i18n.SetLocale(locale)
		for name, show := range map[string]func(string){
			"notice": func(text string) { Notice(Caution, "Warning", text, nil) },
			"error":  func(text string) { InlineError(text) },
			"status": func(text string) { Status(text) },
		} {
			t.Run(locale+"/"+name, func(t *testing.T) {
				sibling, message := true, "Keep this content dismissed"
				tt := bindui.NewTester(func() {
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
						if sibling {
							show("Temporary sibling")
						}
						show(message)
					})
				}, float32(560), float32(400))
				// Close the second feedback with its actual native keyboard
				// control, not by changing the source message or a test state.
				tt.Key(0, ui.KeyTab)
				tt.Key(0, ui.KeyTab)
				tt.Key(0, ui.KeyEnter)
				if tt.HasText(message) || !tt.HasText("Temporary sibling") {
					t.Fatal("keyboard close changed the wrong feedback")
				}
				sibling = false
				for range 5 {
					tt.Update()
				}
				if tt.HasText(message) {
					t.Fatal("same content reappeared when its sibling changed row index")
				}
				message = "A genuinely new message"
				tt.Update()
				if !tt.HasText(message) {
					t.Fatal("new content inherited the previous dismissal")
				}
			})
		}
	}
}
