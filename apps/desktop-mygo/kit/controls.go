package kit

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"winone/desktopmygo/kit/icons"
	"winone/modules/nativeui/hint"
)

// Button is the ordinary action: MyGo's button with an optional icon
// before its label. busy shows a turning loader in place of the icon and
// disables the button, as the React window's Button did.
func Button(label string, icon *ui.SVG, busy bool) ui.Element {
	return decorate(ui.Button(""), label, icon, busy)
}

// PrimaryButton is the one main action of a view.
func PrimaryButton(label string, icon *ui.SVG, busy bool) ui.Element {
	return decorate(ui.PrimaryButton(""), label, icon, busy)
}

// DangerButton confirms an action that removes or ends something.
func DangerButton(label string, icon *ui.SVG, busy bool) ui.Element {
	c := ui.Current()
	t := c.Theme()
	b := decorate(ui.ButtonBase(), label, icon, busy)
	fill := s.Palette.Danger

	b.Style(s.Pressed(s.Background(t.Danger.Mix(t.Text, .15))), s.Hover(s.Background(t.Danger.Mix(t.Background, .12))))
	text := s.Hex("#ffffff")
	if t.Dark {
		text = s.Hex("#1a1a1a")
	}

	return b.Style(s.Padding(t.Space(2), t.Space(4))).Style(s.Gap(t.Space(2))).Style(s.Radius(t.Radius)).Style(s.Background(fill), s.TextColor(text))
}

// GhostButton has no face until hovered, for secondary actions inside
// rows and toolbars.
func GhostButton(label string, icon *ui.SVG, busy bool) ui.Element {
	c := ui.Current()
	t := c.Theme()

	b := decorate(ui.ButtonBase(), label, icon, busy).Style(s.Padding(t.Space(2), t.Space(3)), s.Gap(t.Space(2)), s.Radius(t.Radius))

	b.Style(s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)))
	return b
}

// IconButton is a square button showing only icon. label names it for
// assistive technology and shows as its tooltip.
func IconButton(icon *ui.SVG, label string) ui.Element {
	b := hint.Attach(ui.ButtonBase().Style(s.Width(ControlHeight), s.Height(ControlHeight), s.Radius(ControlRadius), s.Justify(s.Center), s.Align(s.Center)).Label(label), label)
	b.Style(s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)))
	b.Children(func() { ui.Icon(icon).Style(s.FontSize(16)) })
	return b
}

// CompactIconButton is a dense icon-only button for list rows and inline bars.
func CompactIconButton(icon *ui.SVG, label string) ui.Element {
	b := hint.Attach(ui.ButtonBase().Style(s.Width(28), s.Height(28), s.Radius(ItemRadius), s.Justify(s.Center), s.Align(s.Center)).Label(label), label)
	b.Style(s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)))
	b.Children(func() { ui.Icon(icon).Style(s.FontSize(15)) })
	return b
}

// OutlineIconButton is IconButton with a visible face, for actions that
// float over content, as the save rail's.
func OutlineIconButton(icon *ui.SVG, label string, primary bool) ui.Element {
	c := ui.Current()
	t := c.Theme()
	var b ui.Element
	if primary {
		b = ui.PrimaryButton("")
	} else {
		b = ui.Button("")
	}

	return hint.Attach(b.Style(s.Width(ControlHeight+4), s.Height(ControlHeight+4)).Style(s.Padding(0)).Style(s.Justify(s.Center), s.Align(s.Center)).
		Label(label), label).Style(s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: s.RGBA(0, 0, 0, shadowAlpha(t))})).
		Children(func() { ui.Icon(icon).Style(s.FontSize(16)) })
}

func shadowAlpha(t *ui.Theme) float32 {
	if t.Dark {
		return 0.35
	}
	return 0.08
}

func decorate(b ui.Element, label string, icon *ui.SVG, busy bool) ui.Element {
	if busy {
		b.Disabled(true)
	}

	return b.Style(s.MinHeight(ControlHeight)).Children(func() {

		switch {
		case busy:
			Loader()
		case icon != nil:
			ui.Icon(icon).Style(s.FontSize(16))
		}
		if label != "" {
			ui.Text(label).Style(s.SingleLine(true))
		}
	})
}

// Loader is the small turning circle of work in progress.
func Loader() ui.Element {
	spin := ui.Icon(icons.LoaderCircle).Style(s.FontSize(16))

	loop := ui.Loop(time.Second, ui.Linear)
	return spin.Style(s.Rotate(func() float32 { return loop.Get() * 360 }))
}
