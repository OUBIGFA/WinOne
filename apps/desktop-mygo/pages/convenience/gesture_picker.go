package convenience

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/modules/nativeui/bindui"

	"winone/desktopmygo/core"
	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
)

// strokeWindow is a top-level window the Host found.
type strokeWindow struct {
	Window      int64  `json:"window"`
	ProcessID   int    `json:"processId"`
	ProcessPath string `json:"processPath"`
	WindowClass string `json:"windowClass"`
	Title       string `json:"title"`
}

// pathPicker picks a program by its window: drag the crosshair onto it
// and let go, and the Host reads the window under the pointer then
// (stroke.inspect.target; no global hook is installed); or choose it from
// the list of open windows (stroke.windows.list).
//
// React source: StrokePathPicker in features/mouse-gestures-controls.tsx.
type pathPicker struct {
	env      *core.Env
	busy     bool
	err      string
	dragging bool
	windows  []strokeWindow
	open     bool
}

func (p *pathPicker) capture(pick func(strokeWindow)) {
	p.busy, p.err = true, ""
	core.Go(p.env, func() (strokeWindow, error) {
		var target strokeWindow
		err := p.env.Host.CallCompletingInto("stroke.inspect.target", nil, &target)
		return target, err
	}, func(target strokeWindow, err error) {
		p.busy = false
		if err != nil {
			p.err = err.Error()
			return
		}
		pick(target)
	})
}

func (p *pathPicker) list() {
	p.busy, p.err = true, ""
	core.Go(p.env, func() ([]strokeWindow, error) {
		var windows []strokeWindow
		err := p.env.Host.CallCompletingInto("stroke.windows.list", nil, &windows)
		return windows, err
	}, func(windows []strokeWindow, err error) {
		p.busy = false
		if err != nil {
			p.err = err.Error()
			return
		}
		p.windows, p.open = windows, true
	})
}

func (p *pathPicker) View(disabled bool, pick func(strokeWindow)) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			drag := kit.Button(i18n.T("stroke.addPath"), icons.Crosshair, false).Disabled(disabled || p.busy).
				Description(i18n.T("stroke.dragPath"))
			if p.dragging {

				drag.Style(s.Cursor(s.CursorCrosshair))
			}
			// Pressing takes the pointer; its release, wherever it is,
			// names the window under it.

			drag.OnPointer(func(ev ui.PointerEvent) {
				defer func() {
					if ev.Kind == ui.PointerRelease {
						bindui.Refresh()
					} else {
						drag.Repaint()
					}
				}()
				switch {
				case ev.Kind == ui.PointerPress && ev.Button == 0:
					p.dragging = true
					return
				case ev.Kind == ui.PointerRelease && p.dragging:
					p.dragging = false
					p.capture(pick)
					return
				}
				return
			})
			kit.Button(i18n.T("stroke.chooseWindow"), icons.Monitor, false).Disabled(disabled || p.busy).OnClick(bindui.Action(func() {
				p.list()
			}))
		})
		if p.err != "" {
			kit.Notice(kit.Failure, "", p.err, nil)
		}
	})
	if !p.open {
		return
	}

	kit.Dialog(&p.open, kit.DialogOptions{
		Title: i18n.T("stroke.windows"), Width: 576, Cancel: i18n.T("common.close"),
		Body: func() {
			ui.Row().Children(func() {
				kit.Button(i18n.T("stroke.refreshWindows"), icons.RefreshCw, p.busy).Disabled(p.busy).OnClick(bindui.Action(func() {
					p.list()
				}))
			})
			if len(p.windows) == 0 {
				kit.Help(i18n.T("stroke.noWindows"))
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Role(ui.RoleList).Children(func() {
				for _, target := range p.windows {
					b := ui.ButtonBase().Key(target.Window).Style(s.Width(s.Fill), s.Padding(8), s.Justify(s.Start), s.Radius(kit.ItemRadius)).Label(target.Title)

					b.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
					b.Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(4)).Children(func() {
							ui.Text(target.Title).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
							kit.Help(target.ProcessPath)
						})
					})

					b.OnClick(bindui.Action(func() {
						pick(target)
						p.open = false
					}))
				}
			})
		},
	})
}
