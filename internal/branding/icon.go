// Package branding contains generated application artwork.
package branding

import _ "embed"

//go:embed icon.ico
var Icon []byte

//go:embed icon-dark.ico
var iconDark []byte

// NativeLogo is a 128-pixel light-theme derivative; keep the full-size master
// out of GDI icon allocations. The common build regenerates it with the ICO.
//
//go:embed logo-native.png
var NativeLogo []byte

//go:embed logo-native-dark.png
var nativeLogoDark []byte
