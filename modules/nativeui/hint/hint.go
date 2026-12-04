// Package hint owns the app's unified hover popup. Native layered popups and
// C++ Direct2D/DirectWrite overlays consume the same style.json tokens.
package hint

import (
	_ "embed"
	"encoding/json"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

//go:embed style.json
var source []byte

type palette struct {
	Background, Foreground, Border, Shadow string
	ShadowAlpha                            float32
}

type style struct {
	Colors                                                        palette
	FontFamily                                                    string
	FontSize, LineHeight, Radius, BorderWidth, PaddingX, PaddingY float32
	FontWeight                                                    int
	Offset, MaxWidth, ShadowOffsetY, ShadowBlur                   float32
	FadeDurationMs, DelayMs, WarmMs                               int
}

// Metrics holds the shared sizing, spacing, shadow, and timing tokens for
// every hover tooltip surface.
type Metrics struct {
	FontFamily                                                    string
	FontSize, LineHeight, Radius, BorderWidth, PaddingX, PaddingY float32
	FontWeight                                                    int
	Offset, MaxWidth, ShadowOffsetY, ShadowBlur                   float32
	FadeDuration, Delay, Warm                                     time.Duration
}

var shared = func() style {
	var value style
	if err := json.Unmarshal(source, &value); err != nil {
		panic(err)
	}
	return value
}()

// Spec returns the shared geometry and timing tokens from style.json.
func Spec() Metrics {
	return Metrics{
		FontFamily:    shared.FontFamily,
		FontSize:      shared.FontSize,
		FontWeight:    shared.FontWeight,
		LineHeight:    shared.LineHeight,
		Radius:        shared.Radius,
		BorderWidth:   shared.BorderWidth,
		PaddingX:      shared.PaddingX,
		PaddingY:      shared.PaddingY,
		Offset:        shared.Offset,
		MaxWidth:      shared.MaxWidth,
		ShadowOffsetY: shared.ShadowOffsetY,
		ShadowBlur:    shared.ShadowBlur,
		FadeDuration:  time.Duration(shared.FadeDurationMs) * time.Millisecond,
		Delay:         time.Duration(shared.DelayMs) * time.Millisecond,
		Warm:          time.Duration(shared.WarmMs) * time.Millisecond,
	}
}

// Colors returns a complete pair: no caller mixes a dark surface with the
// current window's ordinary foreground.
func Colors(_ bool) (background, foreground, border ui.Color) {
	colors := shared.Colors
	return ui.Hex(colors.Background), ui.Hex(colors.Foreground), ui.Hex(colors.Border)
}

// Shadow returns the single soft elevation layer shared by hover tooltips.
func Shadow(_ bool) (offsetX, offsetY, blur, spread float32, color ui.Color) {
	colors := shared.Colors
	return 0, shared.ShadowOffsetY, shared.ShadowBlur, 0, ui.Hex(colors.Shadow).Alpha(colors.ShadowAlpha)
}

func styleTip(c *ui.Context, tip ui.Element, text string, enter ui.Motion) {
	background, foreground, border := Colors(c.Theme().Dark)
	if c.Preferences().HighContrast {
		border = foreground.Alpha(0.75)
	}
	sx, sy, blur, spread, shadowColor := Shadow(c.Theme().Dark)
	fontSize := shared.FontSize * c.Theme().FontSize / 14
	dur := time.Duration(shared.FadeDurationMs) * time.Millisecond
	if c.Preferences().ReduceMotion {
		dur = -1
	}
	tip.MaxWidth(shared.MaxWidth).Padding(shared.PaddingY, shared.PaddingX).
		Radius(shared.Radius).Background(background).Border(shared.BorderWidth, border).
		Shadow(sx, sy, blur, spread, shadowColor).
		TextColor(foreground).Font(shared.FontFamily).FontSize(fontSize).FontWeight(shared.FontWeight).LineHeight(shared.LineHeight).
		Transition(ui.ElementTransition{
			Duration:     dur,
			Ease:         ui.EaseOut,
			ExitDuration: -1,
			Enter:        &enter,
		}).
		Children(func() {
			// A bold parent must not turn an informational hint into a heading.
			// Keep the text on its own transparent layer: MyGo then uses
			// DirectWrite grayscale coverage, as the capture overlay does,
			// rather than RGB subpixels against the opaque dark hint surface.
			ui.Text(c, text).TextColor(foreground).Font(shared.FontFamily).FontSize(fontSize).FontWeight(shared.FontWeight).LineHeight(shared.LineHeight).Cache()
		})
}

// Attach uses MyGo's hover/focus timing, placement and accessibility, placing
// the tooltip above the anchor (or below when space above is insufficient).
func Attach(c *ui.Context, anchor ui.Element, text string) ui.Element {
	if text == "" {
		return anchor
	}
	anchor.Description(text)
	ui.TooltipBase(c, anchor, func(tip ui.Element) {
		styleTip(c, tip, text, ui.Motion{Opacity: 0, Y: 4, Flip: true})
		tip.AttachTo(anchor, ui.AnchorTop, ui.AnchorBottom).Margin(0, 0, shared.Offset, 0)
	})
	return anchor
}

// AttachSide places the tooltip beside a vertical rail control (such as the
// collapsed sidebar) so it does not cover sibling icons above or below.
func AttachSide(c *ui.Context, anchor ui.Element, text string) ui.Element {
	if text == "" {
		return anchor
	}
	anchor.Description(text)
	ui.TooltipBase(c, anchor, func(tip ui.Element) {
		styleTip(c, tip, text, ui.Motion{Opacity: 0, X: -4, Flip: true})
		tip.AttachTo(anchor, ui.AnchorEnd, ui.AnchorStart).Margin(0, 0, 0, shared.Offset)
	})
	return anchor
}

// LinkPreview adapts markdown.Options.Preview so Markdown links share the exact
// same unified tooltip surface instead of falling back to MyGo's default tip.
func LinkPreview(c *ui.Context, dest string) func(ui.Element) {
	if dest == "" || strings.HasPrefix(dest, "#") {
		return nil
	}
	return func(tip ui.Element) {
		styleTip(c, tip, dest, ui.Motion{Opacity: 0, Y: 4, Flip: true})
	}
}
