//go:build !ios && !android

package diagram

import "embed"

// The editor's compressed Inter faces for SVG files with embedded fonts.
//
//go:embed fonts/inter-*.woff2
var webFonts embed.FS
