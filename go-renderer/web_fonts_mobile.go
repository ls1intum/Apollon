//go:build ios || android

package diagram

import "embed"

// The apps show PDF pages, so their libraries omit the web fonts.
// Options.EmbedInter returns an error on these platforms.
var webFonts embed.FS
