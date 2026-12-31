// Package brotli replaces the real package in the mobile libraries. The font
// package refers to it for WOFF2 files only, which the apps never load. The real
// package links the HTTP and TLS stacks of Go through its HTTP helper.
package brotli

import (
	"errors"
	"io"
)

var errUnsupported = errors.New("brotli: WOFF2 fonts are not supported in the mobile libraries")

// Reader fails on every read.
type Reader struct{}

// NewReader returns a reader that fails on every read.
func NewReader(io.Reader) *Reader { return &Reader{} }

func (*Reader) Read([]byte) (int, error) { return 0, errUnsupported }

// Writer fails on every write.
type Writer struct{}

// NewWriter returns a writer that fails on every write.
func NewWriter(io.Writer) *Writer { return &Writer{} }

func (*Writer) Write([]byte) (int, error) { return 0, errUnsupported }

// Close does nothing.
func (*Writer) Close() error { return nil }
