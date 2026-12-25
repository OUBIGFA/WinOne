package interconnect

import (
	"encoding/base64"
	"math"
	"net/url"
	"strconv"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"

	"winone/desktopmygo/i18n"
	"winone/desktopmygo/kit"
)

// qrCache keeps decoded QR codes by their source text: the services send
// the same picture on every poll.
var qrCache sync.Map

// Use exactly the address copied by this page. A worker's separate cached SVG
// can belong to an older address/key; it must never choose the scan destination.
func linkQRCode(link string) string {
	data, err := qrcode.Encode(link, qrcode.Medium, 256)
	if err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(data)
}

// qrSource decodes a QR code the transfer services give: a data URL of a
// picture, or SVG text. It returns nil for anything else.
func qrSource(value string) ui.ImageSource {
	if value == "" {
		return nil
	}
	if cached, ok := qrCache.Load(value); ok {
		return cached.(ui.ImageSource)
	}
	var data []byte
	switch {
	case strings.HasPrefix(value, "data:"):
		header, body, ok := strings.Cut(value, ",")
		if !ok {
			return nil
		}
		if strings.HasSuffix(header, ";base64") {
			decoded, err := base64.StdEncoding.DecodeString(body)
			if err != nil {
				return nil
			}
			data = decoded
		} else {
			decoded, err := url.PathUnescape(body)
			if err != nil {
				return nil
			}
			data = []byte(decoded)
		}
	case strings.Contains(value, "<svg"):
		data = []byte(value)
	default:
		return nil
	}
	source, err := ui.DecodeImage(data)
	if err != nil {
		return nil
	}
	qrCache.Store(value, source)
	return source
}

// qrImage shows a QR code on white, as scanners need, at a fixed size.
func qrImage(value, label string) {
	source := qrSource(value)
	if source == nil {
		return
	}
	pal := kit.Colors()

	ui.Box().Style(s.Width(208), s.Height(208), s.Padding(8), s.Radius(kit.PanelRadius), s.Background(s.RGB(255, 255, 255)), s.BorderWidth(1), s.BorderColor(pal.Hairline)).
		Children(func() {
			ui.Image(func() ui.ImageSource { return source }).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill)).Label(label).Role(ui.RoleImage)
		})
}

// size formats bytes as KiB or MiB with at most one decimal and grouped
// thousands, as the React page's Intl.NumberFormat did.
func size(n float64) string {
	unit, value := " KiB", n/1024
	if n >= 1048576 {
		unit, value = " MiB", n/1048576
	}
	text := strconv.FormatFloat(math.Round(value*10)/10, 'f', -1, 64)
	whole, fraction, _ := strings.Cut(text, ".")
	for i := len(whole) - 3; i > 0 && whole[i-1] != '-'; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if fraction != "" {
		whole += "." + fraction
	}
	return whole + unit
}

// tr reads an interconnect string.
func tr(key string, args ...any) string { return i18n.T("interconnect."+key, args...) }
