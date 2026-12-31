module github.com/ls1intum/Apollon/go-renderer/mobile

go 1.26.0

toolchain go1.26.12

require (
	github.com/ls1intum/Apollon/go-renderer v0.0.0
	golang.org/x/mobile v0.0.0-20261210021432-8278c22f72ca
)

require (
	github.com/andybalholm/brotli v1.2.7 // indirect
	github.com/go-text/typesetting v0.3.6-0.20261216161946-8e486eb17925 // indirect
	github.com/golang/freetype v0.0.0-20170609003504-e2365dfdc4a0 // indirect
	github.com/tdewolff/font v0.0.0-20261010204837-88a7f6b56918 // indirect
	github.com/tdewolff/parse/v2 v2.25.0 // indirect
	golang.org/x/image v0.49.0 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
)

replace github.com/ls1intum/Apollon/go-renderer => ../

// See the package comment. This removes about a fifth of the library.
replace github.com/andybalholm/brotli => ./nobrotli
