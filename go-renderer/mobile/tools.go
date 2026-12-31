//go:build tools

package apollon

// Keep the build tools and the packages that they compile into the binding in go.mod.
import (
	_ "golang.org/x/mobile/bind"
	_ "golang.org/x/mobile/cmd/gobind"
	_ "golang.org/x/mobile/cmd/gomobile"
)
