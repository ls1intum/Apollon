#!/usr/bin/env bash
# Builds the library for one platform into dist/. Usage: ./build.sh ios|android
set -euo pipefail
cd "$(dirname "$0")"

platform="${1:-}"
case "$platform" in
  ios)
    out=ApollonRenderer.xcframework
    args=(-target=ios,iossimulator -iosversion=26.0)
    ;;
  android)
    out=apollon-renderer.aar
    args=(-target=android/arm64,android/arm,android/amd64 -androidapi 30 -javapkg=de.tum.cit.ase)
    ;;
  *)
    echo "usage: $0 ios|android" >&2
    exit 2
    ;;
esac

# The renderer works offline. The network stack of Go would add about 2 MB.
if go list -deps . | grep -qx 'net/http'; then
  echo "error: a dependency links net/http, see nobrotli" >&2
  exit 1
fi

# Use the gomobile version from go.mod, so that the bindings match the runtime.
mkdir -p dist
GOBIN="$PWD/dist/bin" go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
rm -rf "dist/$out"
PATH="$PWD/dist/bin:$PATH" gomobile bind "${args[@]}" -trimpath -ldflags='-s -w' -o "dist/$out" .

# The licenses of the font and of all linked modules must accompany the library.
{
  echo "Inter"
  cat ../fonts/LICENSE-InterFont
  go list -deps -f '{{with .Module}}{{.Path}} {{.Dir}}{{end}}' . golang.org/x/mobile/bind | sort -u |
    while read -r module directory; do
      [[ "$module" == github.com/ls1intum/Apollon/* || "$module" == github.com/andybalholm/brotli ]] && continue
      printf '\n%s\n' "$module"
      cat "$directory"/LICENSE*
      # FreeType is dual licensed. We use it under the FreeType License.
      if [[ -f "$directory/licenses/ftl.txt" ]]; then cat "$directory/licenses/ftl.txt"; fi
    done
  printf '\nGo\n'
  # Homebrew keeps the license next to GOROOT.
  goroot="$(go env GOROOT)"
  cat "$goroot/LICENSE" 2>/dev/null || cat "$goroot/../LICENSE"
} > dist/THIRD-PARTY-NOTICES.txt
