package resultui

import (
	"github.com/egoist/mygo/ui"
	"winone/internal/branding"
)

// Preserve the complete brand asset, including its original proportions and
// whitespace. Only the enclosing control has a circular shape.
func toolbarLogo(dark bool) *ui.Bitmap {
	key := "bitmap/toolbar-logo-light"
	if dark {
		key = "bitmap/toolbar-logo-dark"
	}
	if value, ok := iconCache.Load(key); ok {
		return value.(*ui.Bitmap)
	}
	bitmap, err := ui.DecodeBitmap(branding.LogoForTheme(dark))
	if err != nil {
		panic(err)
	}
	value, _ := iconCache.LoadOrStore(key, bitmap)
	return value.(*ui.Bitmap)
}
