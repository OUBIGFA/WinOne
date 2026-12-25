package kit

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// The type ramp: a fixed scale with a ratio of about 1.15 between steps,
	// relative to the theme's FontSize (14 DIPs times Windows' text size).
	// Roles, not sizes, are what pages choose.
)

const (
	captionSize = 13.0 / 14
	helpSize    = 14.0 / 14
	headingSize = 18.0 / 14
	titleSize   = 24.0 / 14
)

// Caption is metadata: counts, timestamps, badges' companions.
func Caption(s string) ui.Element {
	c := ui.Current()
	t := c.Theme()

	return ui.Text(s).Style(style.FontSize(t.Rem(captionSize)), style.TextColor(style.Palette.TextMuted))
}

// Help explains a setting or a state, below or beside what it explains.
func Help(s string) ui.Element {
	c := ui.Current()
	t := c.Theme()

	return ui.Text(s).Style(style.FontSize(t.Rem(helpSize)), style.LineHeight(1.45), style.TextColor(style.Palette.TextMuted))
}

// Body is ordinary text.
func Body(s string) ui.Element { return ui.Text(s).Style(style.LineHeight(1.45)) }

// Strong names a row, an item or a field.
func Strong(s string) ui.Element { return ui.Text(s).Style(style.FontWeight(600)) }

// Label names a setting row; it is ordinary weight so a page of rows does
// not shout, with the group heading carrying the emphasis.
func Label(s string) ui.Element {
	c := ui.Current()

	return ui.Text(s).Style(style.FontSize(c.Theme().Rem(15.0/14)), style.LineHeight(1.4))
}

// Heading titles a group of settings.
func Heading(s string) ui.Element {
	c := ui.Current()

	return ui.Text(s).Style(style.FontSize(c.Theme().Rem(headingSize)), style.FontWeight(600), style.LineHeight(1.35))
}

// Title is the largest role: a dialog's or an empty state's title.
func Title(s string) ui.Element {
	c := ui.Current()

	return ui.Text(s).Style(style.FontSize(c.Theme().Rem(titleSize)), style.FontWeight(600), style.LineHeight(1.3))
}

// Mono shows code, a path or an identifier.
func Mono(s string) ui.Element {
	c := ui.Current()

	return ui.Text(s).Style(style.Font(MonoFont), style.FontSize(c.Theme().Rem(helpSize)))
}

// HelpSize returns the size of Help text, for elements styled alike.
func HelpSize() float32 { c := ui.Current(); return c.Theme().Rem(helpSize) }

// CaptionSize returns the size of Caption text.
func CaptionSize() float32 { c := ui.Current(); return c.Theme().Rem(captionSize) }
