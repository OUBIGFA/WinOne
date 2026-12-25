// Package hint owns the app's unified hover popup. Native layered popups and
// C++ Direct2D/DirectWrite overlays consume the same style.json tokens.
package hint

import (
	_ "embed"
	"encoding/json"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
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
func Colors(_ bool) (background, foreground, border s.Color) {
	colors := shared.Colors
	return s.Hex(colors.Background), s.Hex(colors.Foreground), s.Hex(colors.Border)
}

// Shadow returns the single soft elevation layer shared by hover tooltips.
func Shadow(_ bool) (offsetX, offsetY, blur, spread float32, color s.Color) {
	colors := shared.Colors
	return 0, shared.ShadowOffsetY, shared.ShadowBlur, 0, s.Hex(colors.Shadow).Alpha(colors.ShadowAlpha)
}

func styleTip(tip ui.Element, text string, dx, dy float32) {
	c := ui.Current()
	background, foreground, border := Colors(c.Theme().Dark)
	if c.Preferences().HighContrast {
		border = foreground.Alpha(.75)
	}
	sx, sy, blur, spread, shadowColor := Shadow(c.Theme().Dark)
	fontSize := shared.FontSize * c.Theme().FontSize / 14
	font := s.Of(s.TextColor(foreground), s.Font(shared.FontFamily), s.FontSize(fontSize), s.FontWeight(s.Weight(shared.FontWeight)), s.LineHeight(shared.LineHeight))
	tip.Style(s.MaxWidth(shared.MaxWidth), s.Padding(shared.PaddingY, shared.PaddingX), s.Radius(shared.Radius), s.Background(background), s.BorderWidth(shared.BorderWidth), s.BorderColor(border), s.Shadow(s.BoxShadow{X: sx, Y: sy, Blur: blur, Spread: spread, Color: shadowColor}), font)
	if !c.Preferences().ReduceMotion {
		tip.Style(s.Enter(s.Opacity(0), s.Translate(dx, dy)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: Spec().FadeDuration, Ease: ui.EaseOut}}))
	}
	// Keep DirectWrite text on a transparent layer for grayscale coverage.
	ui.Text(text).Style(font).Cache()
}

func Attach(anchor ui.Element, text string) ui.Element { return attach(anchor, text, ui.SideTop, 0, 4) }
func AttachSide(anchor ui.Element, text string) ui.Element {
	return attach(anchor, text, ui.SideRight, -4, 0)
}
func attach(anchor ui.Element, text string, side ui.Side, dx, dy float32) ui.Element {
	if text != "" {
		ui.TooltipBase(anchor, text, func(tip ui.Element) { styleTip(tip, text, dx, dy) })
		anchor.TooltipPlacement(ui.Placement{Side: side, Align: s.Center, Offset: shared.Offset})
	}
	return anchor
}

// LinkPreview adapts markdown.Options.Preview so Markdown links share the exact
// same unified tooltip surface instead of falling back to MyGo's default tip.
func LinkPreview(dest string) func(ui.Element) {
	if dest == "" || strings.HasPrefix(dest, "#") {
		return nil
	}
	return func(tip ui.Element) {

		styleTip(tip, dest, 0, 4)
	}
}
