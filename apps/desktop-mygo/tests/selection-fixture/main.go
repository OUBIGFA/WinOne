// selection-fixture uses the same MyGo inputs and selectable text as WinOne.
// It runs only on the explicitly selected, isolated test desktop.
package main

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/modules/nativeui/bindui"
)

func main() {
	value := "Before WinOneSelection after"
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "WinOne selection native fixture", Width: 650, Height: 300, Content: ui.View(bindui.View(func() {
			ui.Column().Style(s.Padding(24), s.Gap(20)).Children(func() {

				bindui.Input(&value).Style(s.Width(500)).Label("Selection input")
				ui.Column().Selectable().Children(func() { ui.Text("WinOne paragraph selection").Style(s.FontSize(18)) })
			})
		}))})
	})
	mygo.App.Run()
}
