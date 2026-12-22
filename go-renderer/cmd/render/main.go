// Command render converts a single JSON file or serves the benchmark endpoint.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	diagram "github.com/ls1intum/Apollon/go-renderer"
)

func (options renderer) serveSVG(w http.ResponseWriter, r *http.Request) {
	options.serve(w, r, false)
}

func (options renderer) servePDF(w http.ResponseWriter, r *http.Request) {
	options.serve(w, r, true)
}

func (options renderer) serve(w http.ResponseWriter, r *http.Request, pdf bool) {
	if !pdf && r.URL.Query().Get("embedFonts") != "false" {
		http.Error(w, "only embedFonts=false supported", http.StatusBadRequest)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
	if err != nil {
		http.Error(w, "input too large or unreadable", http.StatusRequestEntityTooLarge)
		return
	}
	render, mime := diagram.Options(options).Render, "image/svg+xml"
	if pdf {
		render, mime = diagram.Options(options).RenderPDF, "application/pdf"
	}
	result, err := render(raw)
	if err != nil {
		http.Error(w, "unsupported diagram", http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(result)
}

type renderer diagram.Options

func main() {
	var paths []string
	format := flag.String("format", "svg", "output format for a file: svg or pdf")
	flag.Func("font", "TTF, OTF or TTC fallback after Inter, repeat in preference order", func(path string) error { paths = append(paths, path); return nil })
	aligned := flag.Bool("pixel-aligned-ink", false, "include pixel-rounded glyph bounds for Linux Chromium")
	strict := flag.Bool("strict-glyphs", false, "reject labels missing glyphs during layout")
	listen := flag.String("listen", "", "benchmark HTTP address, e.g. 127.0.0.1:8080")
	flag.Parse()
	fonts, err := diagram.LoadFonts(paths...)
	if err != nil {
		log.Fatal(err)
	}
	options := diagram.Options{Fonts: fonts, StrictGlyphs: *strict, PixelAlignedInk: *aligned}
	if *listen != "" {
		mux := http.NewServeMux()
		mux.HandleFunc("POST /api/converter/svg", renderer(options).serveSVG)
		mux.HandleFunc("POST /api/converter/pdf", renderer(options).servePDF)
		mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "OK") })
		server := http.Server{Addr: *listen, Handler: mux, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
		log.Fatal(server.ListenAndServe())
	}
	if flag.NArg() != 1 {
		log.Fatal("usage: render [-format svg|pdf] <model.json>  or  render -listen 127.0.0.1:8080")
	}
	raw, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	render := options.Render
	switch *format {
	case "pdf":
		render = options.RenderPDF
	case "svg":
	default:
		log.Fatal("format must be svg or pdf")
	}
	result, err := render(raw)
	if err != nil {
		log.Fatal(err)
	}
	if _, err = os.Stdout.Write(result); err != nil {
		log.Fatal(err)
	}
}
