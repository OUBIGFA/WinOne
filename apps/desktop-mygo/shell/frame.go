package shell

import (
	"math"
	"winone/modules/nativeui/bindui"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
	"winone/desktopmygo/kit/icons"
	"winone/internal/branding"
	"winone/modules/nativeui/hint"
)

var lightLogo = decodeLogo(false)
var darkLogo = decodeLogo(true)

func decodeLogo(dark bool) *ui.Bitmap {
	logo, err := ui.DecodeBitmap(branding.LogoForTheme(dark))
	if err != nil {
		panic(err)
	}
	return logo
}

const titleBarHeight = 44

func kitTheme(dark bool) *ui.Theme { c := ui.Current(); return kit.Theme(c.Preferences(), dark) }

func kitDialog(open *bool, title, message, err, confirm, cancel string) bool {
	return kit.Dialog(open, kit.DialogOptions{Title: title, Message: message, Error: err, Confirm: confirm, Cancel: cancel, Danger: true})
}

// titleBar draws the window's caption: the logo and name, the page's
// refresh, and the window's own buttons. Windows still draws
// the frame, its corners, shadow and resizing edges.
func (s *Shell) titleBar() {
	c := ui.Current()
	t, p := c.Theme(), kit.Colors()
	logo := lightLogo
	if t.Dark {
		logo = darkLogo
	}

	ui.Row().Style(style.Width(style.Fill), style.Height(titleBarHeight), style.Align(style.Stretch), style.Background(style.Palette.Background), style.BorderColor(p.Hairline), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Padding(0, 12, 0, 16), style.Gap(12), style.Align(style.Center)).DragWindow().Children(func() {

			if logo != nil {
				ui.Image(logo).Fit(ui.Contain).Style(style.Width(22), style.Height(22), style.NoShrink(true))
			}
			ui.Text("WinOne").Style(style.FontWeight(600), style.SingleLine(true), style.NoShrink(true))
		})
		ui.Row().Style(style.Padding(0, 4), style.Align(style.Center), style.NoShrink(true)).Children(func() {
			dirty, busy := s.env.Activity.State()
			label := i18n.T("common.refresh")
			if dirty || busy {
				label = i18n.T("settingsDesign.refreshAfterEditing")
			}
			var b ui.Element

			if s.loading {
				b = ui.ButtonBase().Style(style.Width(kit.ControlHeight), style.Height(kit.ControlHeight), style.Justify(style.Center), style.Align(style.Center)).
					Disabled(true).Label(label).Children(func() { kit.Loader() })
			} else {
				b = kit.IconButton(icons.RefreshCw, label).Disabled(dirty || busy)
			}
			b.OnClick(bindui.Action(func() {
				s.refresh()
			}))
		})
		ui.Row().Style(style.Align(style.Stretch), style.NoShrink(true)).Children(func() {
			s.windowButton(icons.Minus, i18n.T("window.minimize"), false, s.window.Minimize)
			if s.window.IsMaximized() {
				s.windowButton(icons.Copy, i18n.T("window.restore"), false, s.window.ToggleMaximize).MaximizeButton()
			} else {
				s.windowButton(icons.Square, i18n.T("window.maximize"), false, s.window.ToggleMaximize).MaximizeButton()
			}
			s.windowButton(icons.X, i18n.T("window.close"), true, s.window.Close)
		})
	})

	if s.loadErr != "" && s.loaded {
		ui.Row().Style(style.Width(style.Fill), style.Padding(8, 16)).Children(func() { kit.InlineError(s.loadErr) })
	}
}

func (s *Shell) windowButton(icon *ui.SVG, label string, closing bool, run func()) ui.Element {
	b := hint.Attach(ui.ButtonBase().Style(style.Width(46), style.Justify(style.Center), style.Align(style.Center)).Label(label), label).FocusRing(false)
	if closing {
		b.Style(style.Hover(style.Background(style.Hex("#c42b1c")), style.TextColor(style.Hex("#ffffff"))), style.Pressed(style.Background(style.Hex("#a62317")), style.TextColor(style.Hex("#ffffff"))))
	} else {
		b.Style(style.Hover(style.Background(style.Palette.SurfaceHover)), style.Pressed(style.Background(style.Palette.SurfacePressed)))
	}
	b.Children(func() { ui.Icon(icon).Style(style.FontSize(16)) })
	b.OnClick(bindui.Action(func() {
		run()
	}))
	return b
}

// sidebar lists the pages: icons only when narrow (the default on
// opening), names beside them when wider. Its right edge drags to any width
// from the icon rail to 360 DIPs; the button above folds and unfolds it.
func (s *Shell) sidebar() {
	c := ui.Current()
	t, p := c.Theme(), kit.Colors()
	compact := s.sidebarWidth < compactWidth

	ui.Column().Style(style.Width(s.sidebarWidth), style.NoShrink(true), style.Height(style.Fill), style.Background(p.Sidebar)).
		Role(ui.RoleGroup).Label(i18n.T("nav.label")).Children(func() {

		ui.Column().Style(style.Padding(8, 8, 4)).Children(func() {
			label := i18n.T("navigation.collapseSidebar")
			if compact {
				label = i18n.T("navigation.expandSidebar")
			}
			b := ui.ButtonBase().Style(style.Width(48), style.Height(36), style.Justify(style.Center), style.Align(style.Center), style.Radius(t.Radius)).Label(label)
			if compact {
				hint.AttachSide(b, label)
			} else {
				hint.Attach(b, label)
			}

			b.Style(style.Hover(style.Background(style.Palette.SurfaceHover)))
			b.Children(func() { ui.Icon(icons.PanelLeft).Style(style.FontSize(18), style.TextColor(style.Palette.TextMuted)) })

			b.OnClick(bindui.Action(func() {
				if compact {
					s.sidebarWidth = s.ui.ExpandedWidth
				} else {
					s.sidebarWidth = collapsedWidth
				}
			}))
		})
		ui.ScrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(4, 8), style.Gap(4)).FocusGroup(ui.Vertical).Children(func() {
			for _, item := range pages() {
				if !item.footer {
					s.navItem(item, compact)
				}
			}
		})

		ui.Column().Style(style.Padding(4, 8, 12), style.Gap(4)).FocusGroup(ui.Vertical).Children(func() {

			for _, item := range pages() {
				if !item.footer {
					continue
				}
				if item.separated {

					ui.Box().Style(style.Height(1), style.Margin(8, 8), style.Background(p.Hairline))
				}
				s.navItem(item, compact)
			}
			s.timedPower(compact)
		})
	})
}

func (s *Shell) navItem(item pageSpec, compact bool) {
	c := ui.Current()
	t, p := c.Theme(), kit.Colors()
	title := i18n.T(item.title)
	selected := item.id == s.page
	row := ui.ButtonBase().Key(item.id).Style(style.Width(style.Fill), style.Height(36), style.Gap(8), style.Align(style.Center), style.Radius(t.Radius)).Label(title).Selected(selected)
	if compact {

		hint.
			// The icon alone, in the middle of the narrow sidebar.
			AttachSide(row.Style(style.Justify(style.Center)), title)
	} else {
		// Icons line up in one column and names start at one edge.

		row.Style(style.Justify(style.Start), style.Padding(0, 12))
	}

	switch {
	case selected:

		row.Style(style.Background(p.Selected))
	default:
		row.Style(style.Hover(style.Background(style.Palette.SurfaceHover)), style.Pressed(style.Background(style.Palette.SurfacePressed)))
	}
	row.Children(func() {
		color := style.Palette.TextMuted
		if selected {
			color = style.Palette.Text
		}
		// A fixed slot centers each icon, whatever its glyph's width.
		ui.Row().Style(style.Width(24), style.Height(24), style.NoShrink(true), style.Justify(style.Center), style.Align(style.Center)).Children(func() {
			ui.Icon(item.icon).Style(style.FontSize(18), style.TextColor(color))
		})
		if !compact {
			// Selected gives the row the accent's text color, meant for an
			// accent fill; the row's fill is neutral, so the label keeps
			// the text color.
			text := ui.Text(title).Style(style.SingleLine(true), style.Grow(1), style.MinWidth(0), style.Shrink(1), style.TextAlign(style.Start), style.TextColor(color))
			if selected {

				text.Style(style.FontWeight(500))
			}
		}
	})
	row.OnClick(bindui.Action(func() {
		s.requestPage(item.id, nil)
	}))
}

// sidebarHandle is the sidebar's right edge, which drags its width.
func (s *Shell) sidebarHandle() {
	p := kit.Colors()
	// The hit area straddles the common edge without reserving a white strip.

	handle := ui.Box().Style(style.Position(style.Absolute), style.Left(s.sidebarWidth-3), style.Top(0), style.Bottom(0), style.Width(5), style.Cursor(style.CursorResizeEW)).
		Focusable().Label(i18n.T("navigation.resizeSidebar")).Role(ui.RoleSplitter)
	handle.Draw(func(painter *ui.Painter, r ui.Rect) {
		line := p.Hairline
		if painter.Hovered() || painter.Pressed() {
			line = painter.Theme().Border
		}
		painter.Fill(ui.Rect{X: r.X + 2, Y: r.Y, W: 1, H: r.H}, line, 0)
	})
	move := func(dx float32) {
		s.sidebarWidth = float32(math.Max(collapsedWidth, math.Min(maxSidebarWidth, float64(s.sidebarWidth+dx))))
	}
	bindui.Drag(handle, func(dx, dy float32) { move(dx) })
	handle.OnPointer(func(e ui.PointerEvent) {
		if e.Kind == ui.PointerRelease {
			s.rememberSidebar()
		}
	})
	handle.OnKey(func(k ui.KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		switch k.Key {
		case ui.KeyLeft:
			move(-16)
		case ui.KeyRight:
			move(16)
		default:
			return false
		}
		s.rememberSidebar()
		bindui.Refresh()
		return true
	})
}

// setSidebarStartup stores how the sidebar opens; the current sidebar
// follows at once, as the React window's setting did.
func (s *Shell) setSidebarStartup(value string) error {
	if value != "expanded" {
		value = "collapsed"
	}
	next := s.ui
	next.SidebarStartup = value
	if err := next.save(s.opts.Directory); err != nil {
		return err
	}
	s.ui = next
	s.sidebarWidth = collapsedWidth
	if value == "expanded" {
		s.sidebarWidth = s.ui.ExpandedWidth
	}
	return nil
}

func (s *Shell) rememberSidebar() {
	if s.sidebarWidth >= compactWidth {
		s.ui.ExpandedWidth = max(minExpandedWidth, s.sidebarWidth)
		_ = s.ui.save(s.opts.Directory)
	}
}

// content frames the page: settings pages scroll in a centered column
// with scroll navigation floating at the right.
func (s *Shell) content() {

	current := spec(s.page)
	// Pages talk to the Host from their first frame: wait for the first
	// snapshot, which starts the Host when needed, as every request of
	// the previous window waited for that start.
	if s.instance == nil && s.loaded {
		if current.make != nil {
			s.instance = current.make(s.env)
		} else {
			s.instance = unavailable(s.env, current)
		}
	}
	s.env.Persistence.BeginFrame()
	ui.Box().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).Children(func() {

		width, _ := bindui.Size()
		margin := float32(32)
		if width-s.sidebarWidth < 640 {
			margin = 16
		}
		// The rail floats over the content's right margin; keep text
		// clear of it without reserving a column.
		railRoom := float32(56)
		scroller := ui.ScrollView().Key(s.page).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(32, margin+railRoom, 40, margin)).TrackScroll(s.scroll).
			Children(func() {
				// The task title belongs to the content, not the window caption.
				// Use the same measure as its page so title, tabs and rows align.
				pageWidth := float32(kit.PageWidth)
				if s.page == "wintray" {
					pageWidth = kit.WidePageWidth
				}
				ui.Column().Style(style.Width(style.Fill), style.MaxWidth(pageWidth), style.Margin(0, style.AutoMargin, 24, style.AutoMargin)).Children(func() {
					kit.Title(i18n.T(current.title)).Role(ui.RoleHeading).Level(1)
				})

				if s.snapshot.RuntimeWarning != "" || s.opts.StartupWarning != "" {
					ui.Column().Style(style.Width(style.Fill), style.MaxWidth(pageWidth), style.Margin(0, style.AutoMargin, 16, style.AutoMargin)).Children(func() {
						warning := s.snapshot.RuntimeWarning
						if s.opts.StartupWarning != "" && !s.snapshot.Administrator && s.snapshot.Settings.Startup != nil && s.snapshot.Settings.Startup.PreferAdministrator {
							if warning != "" {
								warning += "\n"
							}
							warning += s.opts.StartupWarning
						}
						if warning != "" {
							kit.Notice(kit.Info, "", warning, nil)
						}
					})
				}
				// A prefill that could not be read, as React's window showed it.

				if s.intentErr != "" {
					ui.Column().Style(style.Width(style.Fill), style.MaxWidth(pageWidth), style.Margin(0, style.AutoMargin, 16, style.AutoMargin)).Children(func() {
						kit.Notice(kit.Failure, "", s.intentErr, nil)
					})
				}
				s.pageView()
			})
		_ = scroller
		s.env.Persistence.Tick(s.pending != nil)
		if s.env.Persistence.Changed() {
			kit.ReopenNotices()
		}
		s.env.Activity.Report("auto-save", false, s.env.Persistence.Saving(), nil)
		s.rail(s.scroll)
	})
}

// pageView builds the page, or what stands for it until the Host answers.
func (s *Shell) pageView() {
	switch {
	case s.instance != nil:
		s.instance.View()
	case s.loadErr != "":
		kit.Page(func() {
			kit.Notice(kit.Failure, i18n.T("common.failed"), s.loadErr, func() {
				kit.Button(i18n.T("common.reconnect"), icons.RefreshCw, s.loading).OnClick(bindui.Action(func() {
					s.refresh()
				}))
			})
		})
	default:
		kit.Page(func() { kit.Skeleton(6) })
	}
}

// rail keeps scroll navigation and an explicit retry only after a failed save.
func (s *Shell) rail(scroll *ui.ScrollState) {

	rail := s.env.Persistence
	ui.Column().Style(style.Position(style.Absolute), style.Right(16), style.Bottom(16), style.Gap(8), style.Align(style.Center)).Children(func() {
		if rail.Failed() {
			kit.OutlineIconButton(icons.RefreshCw, i18n.T("common.retry"), false).OnClick(bindui.Action(func() {
				kit.ReopenNotices()
				rail.Retry()

				bindui.After(0)
			}))
		}
		ui.Show(func() bool { return scroll.MaxY() > 1 }, func() {
			top := kit.OutlineIconButton(icons.ArrowUpToLine, i18n.T("navigation.scrollToTop"), false).Disabled(func() bool { return scroll.Y() <= 1 })
			top.OnClick(bindui.Action(func() {
				scroll.ScrollTo(0, 0, ui.Smooth)
			}))
			bottom := kit.OutlineIconButton(icons.ArrowDownToLine, i18n.T("navigation.scrollToBottom"), false).
				Disabled(func() bool { return scroll.Y() >= scroll.MaxY()-1 })
			bottom.OnClick(bindui.Action(func() {
				scroll.ScrollTo(0, scroll.MaxY(), ui.Smooth)
			}))
		})
	})
}
