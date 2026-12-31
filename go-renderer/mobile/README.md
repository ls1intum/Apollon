# Diagram renderer for iOS and Android

This module binds the [Go renderer](../README.md) with [gomobile](https://pkg.go.dev/golang.org/x/mobile/cmd/gomobile). Both apps call it in their own process. It needs no network access and starts no other process.

`Render(model, dark)` returns a PDF page, the regions of all elements as JSON and `ElementAt` for taps. Positions are in points from the top left corner of the page. It is a separate module, so the conversion service does not depend on mobile tooling.

From this directory, build a library into `dist/` with

```sh
./build.sh ios
ANDROID_HOME=<path to the SDK> ANDROID_NDK_HOME=<path to NDK 28 or later> ./build.sh android
```

## Size

Each library contains the Go runtime, the text shaping code and the four Inter faces. [nobrotli](nobrotli) replaces the Brotli package, which would link the HTTP and TLS stacks of Go. The WOFF2 files for SVG exports are left out on iOS and Android.

## Release

Run the [Go renderer mobile](../../.github/workflows/go-renderer-mobile.yml) workflow on `main` with a version. It attaches both libraries, their checksums and the third-party notices to the release `go-renderer-mobile-v<version>`.
On iOS, add the ZIP file and its checksum as a binary target in Swift Package Manager. On Android, declare the release as an Ivy repository, which needs no login. The attached `ivy.xml` describes the AAR.

```kotlin
ivy("https://github.com/ls1intum/Apollon/releases/download") {
    patternLayout {
        artifact("go-renderer-mobile-v[revision]/[artifact].[ext]")
        ivy("go-renderer-mobile-v[revision]/ivy.xml")
    }
}

implementation("de.tum.cit.ase:apollon-renderer:<version>")
```
