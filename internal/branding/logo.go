package branding

// LogoForTheme returns the 128-pixel derivative, sufficient for the 22 DIP
// title/toolbar mark and Windows window icons at common high-DPI settings.
// The complete source canvas and its transparency are retained.
func LogoForTheme(dark bool) []byte {
	if dark {
		return nativeLogoDark
	}
	return NativeLogo
}

// IconForTheme supplies the multi-resolution Windows notification-area icon.
func IconForTheme(dark bool) []byte {
	if dark {
		return iconDark
	}
	return Icon
}
