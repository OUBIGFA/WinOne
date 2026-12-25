package kit

import (
	"time"
	"winone/modules/nativeui/bindui"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit/icons"
	"winone/modules/nativeui/hint"
)

// Reading sizes of long text: AI output and Markdown documents.
// Such text is what its view is for, so it is one step above the interface's
// 14 and has room between lines.
const (
	// ReadingSize is the text's size in the theme's units of 14: 15 DIPs at
	// Windows' default text size.
	ReadingSize = 15.0 / 14
	// readingLineHeight suits Chinese and Latin text in one paragraph.
	readingLineHeight = 1.65
)

type readingKey struct {
	dark bool
	size float32
	text s.Color
}

// readingThemes is touched on the UI thread only.
var readingThemes = map[readingKey]*markdown.Theme{}

// ReadingTheme is the Markdown look of long text for the context's theme.
// The result window set the vocabulary (docs/working-rules/ui.md): headings
// carried by size and space with no weight above 600, 1.6 or more between
// lines, a quiet code block. Syntax colors stay, as the code is read.
// The result is shared; do not change it.
func ReadingTheme() *markdown.Theme {
	c := ui.Current()
	t, p := c.Theme(), Colors()
	key := readingKey{dark: t.Dark, size: t.Rem(ReadingSize), text: s.Palette.Text}
	if th := readingThemes[key]; th != nil {
		return th
	}
	th := &markdown.Theme{
		FontSize:            key.size,
		CodeFont:            MonoFont,
		LineHeight:          readingLineHeight,
		CodeLineHeight:      1.55,
		StrongWeight:        600,
		CodeSize:            0.9,
		BlockSpacing:        0.85,
		ItemSpacing:         0.3,
		CodeBlockBackground: s.Palette.Text.Alpha(0.035),
		CodeBlockBorder:     p.Hairline,
		CodeBlockRadius:     t.Radius,
		TableBorder:         p.Hairline,
		TableHeader:         s.Palette.Text.Alpha(0.035),
		TableCellPadding:    [2]float32{0.75, 0.5},
		QuoteBar:            s.Palette.Border,
	}
	sizes := [6]float32{1.35, 1.2, 1.08, 1, 1, 0.95}
	for i := range th.Headings {
		th.Headings[i] = markdown.HeadingStyle{Size: sizes[i], Weight: 600, Top: 1.5, Bottom: 0.5}
	}
	th.Headings[5].Color = s.Palette.TextMuted
	readingThemes[key] = th
	return th
}

// CodeBlock is a code block of long text, for markdown.Options.CodeBlock:
// its language, a copy button named in WinOne's language (MyGo's own follows
// the window's locale, which WinOne does not set), and the code.
func CodeBlock(b *markdown.CodeBlockView) {
	c := ui.Current()
	t, p := c.Theme(), Colors()

	box := ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Radius(t.Radius), s.BorderWidth(1), s.BorderColor(p.Hairline), s.Background(s.Palette.Text.Alpha(0.035)), s.Overflow(s.Clip)).
		Role(ui.RoleGroup).Label(b.Language)

	copied := bindui.Draft("copied", func() time.Time { return time.Time{} })
	box.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinHeight(32), s.Padding(0, 4, 0, 12), s.Align(s.Center)).Children(func() {
			ui.Text(b.Language).Style(s.FontSize(CaptionSize()), s.TextColor(s.Palette.TextMuted), s.Grow(1)).Unselectable()
			icon := icons.Copy
			if c.Now().Sub(*copied) < 2*time.Second {
				icon = icons.Check

				bindui.After(time.Second)
			}
			label := i18n.T("aiShared.copy")
			// A block still being written is copied once it closes.
			button := hint.Attach(ui.ButtonBase().Style(s.Width(24), s.Height(24), s.Radius(ItemRadius), s.Justify(s.Center), s.Align(s.Center)).Label(label), label).Disabled(b.Open)
			button.Style(s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Focused(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
			button.Children(func() { ui.Icon(icon).Style(s.FontSize(13)) })
			button.OnClick(bindui.Action(func() {

				c.WriteClipboard(b.Code())
				*copied = c.Now()
			}))
		})
		b.Body()
	})
}
