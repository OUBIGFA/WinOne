package resultui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"winone/internal/resultwindow"
	"winone/modules/nativeui/bindui"
)

func (c *Controller) selectionActions() []resultwindow.SelectionAction {
	if c.Initial.Source == "quick-assistant" {
		return resultwindow.QuickAssistantActions(c.Initial.Actions)
	}
	if c.Initial.Actions == nil {
		return resultwindow.DefaultSelectionActions()
	}
	return c.Initial.Actions
}
func (c *Controller) actionLabel(action resultwindow.SelectionAction) string {
	if c.Panel.Language == "en-US" && action.EnglishName != "" {
		return action.EnglishName
	}
	return action.Name
}
func (c *Controller) ToolbarDimensions() (int, int) {
	count := 0
	for _, action := range c.selectionActions() {
		if action.Enabled {
			count++
		}
	}
	return 120 + 34*count, 44
}

// The only new view is the transient action strip. Every action switches to
// the existing Panel; source-specific presentation is a Panel option.
func (c *Controller) View() {
	context := ui.Current()
	c.Panel.services = context
	if !c.Toolbar {
		c.Panel.View()
		ui.AfterFrame(c.scheduleGrowth)
		ui.AfterFrame(func() { c.selectedText = c.Panel.selected; c.completeSelectionRead() })
		return
	}
	p := c.Panel
	if c.tooltip != nil {
		c.tooltip.frameItems = c.tooltip.frameItems[:0]
		clear(c.tooltip.rects)
	}
	t := p.palette()
	context.SetTheme(t)
	windowSurface(ui.Row(), t).Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.Padding(4)).Label(p.T("划词工具栏", "Selection toolbar")).Children(func() {
		// Widen only the logo's horizontal breathing room. The circular
		// container and the complete original bitmap retain their 22 DIP size.
		ui.Row().Style(s.Width(34), s.Height(30), s.NoShrink(true), s.Justify(s.Center), s.Align(s.Center), s.Cursor(s.CursorGrab)).DragWindow().Label(p.T("拖动工具栏", "Drag toolbar")).Children(func() {
			ui.Box().Style(s.Width(22), s.Height(22), s.NoShrink(true), s.Radius(radiusFull), s.Cursor(s.CursorGrab)).DragWindow().Children(func() {
				ui.Image(toolbarLogo(t.Dark)).Fit(ui.Contain).Style(s.Width(22), s.Height(22), s.Cursor(s.CursorGrab)).DragWindow().Role(ui.RoleNone)
			})
		})
		// Keep the two end icons mirrored while giving the action area a visible
		// native drag handle, independent of the user's configurable actions.
		ui.Row().Style(s.Width(18), s.Height(30), s.NoShrink(true), s.Justify(s.Center), s.Align(s.Center), s.Cursor(s.CursorGrab)).DragWindow().Label(p.T("拖动划词助手", "Drag selection toolbar")).Children(func() {

			ui.Icon(svg("grip")).Style(s.Width(12), s.Height(16), s.NoShrink(true), s.TextColor(t.TextMuted), s.Cursor(s.CursorGrab)).DragWindow().Role(ui.RoleNone)
		})

		ui.Box().Style(s.Width(1), s.Height(16), s.NoShrink(true), s.Background(t.Border))
		ui.Row().Style(s.Height(34), s.Align(s.Center), s.Gap(4), s.Padding(4, 4)).Children(func() {
			for _, action := range c.selectionActions() {
				if !action.Enabled {
					continue
				}
				button := selectionButton(action.Icon, c.actionLabel(action), p.Busy)
				c.toolbarHint(button, c.actionLabel(action), t)
				button.OnClick(bindui.Action(func() {
					if action.Kind == "copy" {
						c.copy(p.Original)
						if p.Error == "" {
							c.Window.Close()
						}
					} else {
						c.openSelectionAction(action)
					}
				}))
			}
		})

		ui.Box().Style(s.Width(1), s.Height(16), s.NoShrink(true), s.Background(t.Border))
		// Equal side slots mirror the logo; the launch icon (Solar Stars,
		// the Quick assistant's only icon) is independent of the user's
		// configurable action order and remains at the toolbar's end.
		ui.Row().Style(s.Width(34), s.Height(30), s.NoShrink(true), s.Justify(s.Center), s.Align(s.Center)).Label(p.T("快捷助手入口", "Quick assistant entry")).Children(func() {
			label := p.T("在快捷助手中打开", "Open in Quick assistant")
			button := selectionButton("quick-assistant", label, p.Busy, 22)
			c.quickButtonID = button.ID()
			hint := label
			if p.Error != "" {
				hint = p.Error
			}
			c.toolbarHint(button, hint, t)

			button.OnClick(bindui.Action(func() {
				if p.Actions.OpenQuick != nil {
					p.Actions.OpenQuick(p.Original)
				}
			}))
		})
	})
	if c.tooltip != nil {
		c.tooltip.sync(t)
	}
}

func (c *Controller) openSelectionAction(action resultwindow.SelectionAction) {
	if c.tooltip != nil {
		c.tooltip.close()
		c.tooltip = nil
	}
	c.Panel.Action, c.Initial.Action = action.ID, action.ID
	c.Panel.ActionLabel = c.actionLabel(action)
	c.Panel.ActionSelection = action.Selection
	c.Toolbar = false
	c.claimComposerHint()
	// The same tool window (WindowOptions.Panel) becomes the result: it
	// keeps out of the taskbar and gains MyGo's resize edges, the top one too.
	c.Window.SetResizable(true)
	c.Window.SetSize(DefaultResultWidth, DefaultResultHeight)
	c.Window.SetMinimumSize(320, 300)
	if err := c.PrepareFrame(); err != nil {
		c.Panel.Error = err.Error()
		return
	}
	if err := PlaceSelectionWindow(c.Window.NativeHandle(), c.Initial.Anchor); err != nil {
		c.Panel.Error = err.Error()
		return
	}
	c.Window.Show()
	c.selectionResult()
}

func (c *Controller) selectionResult() {
	var selected *resultwindow.SelectionAction
	for _, action := range c.selectionActions() {
		if action.ID == c.Panel.Action {
			value := action
			selected = &value
			break
		}
	}
	if selected == nil {
		c.Panel.Error = c.Panel.T("不支持的划词操作", "Unsupported selection action")
		return
	}
	if selected.Kind == "learn" {
		c.startStudy(*selected, c.Panel.Original, false, false)
		return
	}
	c.Panel.Study = nil
	c.activeStudy = nil
	method, values, err := resultwindow.ActionRequest(*selected, c.Panel.Original, c.Panel.Target, c.Panel.Language)
	if err != nil {
		c.Panel.Error = err.Error()
		return
	}
	ctx, epoch := c.begin("selection")
	params := c.parameters(values)
	if selected.Kind == "translate" {
		params = c.translationParameters(values)
	}
	go func() {
		result, err := c.Client.Work(ctx, method, params, nil, c.progress(epoch, false))
		c.finish(epoch, func() { c.acceptResult(result) }, err)
	}()

}

// A toolbar hover changes only its face color. A fixed size and padding
// keep the icon still; the base button keeps keyboard and focus behavior.
func selectionButton(name, label string, disabled bool, iconSize ...float32) ui.Element {
	c := ui.Current()
	size := float32(18)
	if len(iconSize) > 0 {
		size = iconSize[0]
	}
	t := c.Theme()
	tn := toneFor(t, c.Preferences().HighContrast)
	button := ui.ButtonBase().Label(label).Style(s.Width(30), s.Height(30), s.NoShrink(true), s.Radius(radiusSM), s.Justify(s.Center), s.Align(s.Center), s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer)).Disabled(disabled).
		Children(func() { ui.Icon(svg("toolbar-"+name)).Style(s.Width(size), s.Height(size)) })
	if !disabled {

		button.Style(s.Hover(s.Background(tn.hover)), s.Pressed(s.Background(tn.pressed)))
	}
	return button
}
