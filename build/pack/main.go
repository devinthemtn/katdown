// Command pack zips frontend/dist into frontend/dist.zip, which katdown embeds:
// that takes a third of the space of the files themselves. The Vite build runs
// it from the frontend folder; see vite.config.js.
package main

import (
	"archive/zip"
	"compress/flate"
	"io"
	"log"
	"os"
)

func main() {
	f, err := os.Create("dist.zip")
	if err != nil {
		log.Fatal(err)
	}
	w := zip.NewWriter(f)
	w.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, flate.BestCompression)
	})
	if err := w.AddFS(os.DirFS("dist")); err != nil {
		log.Fatal(err)
	}
	if err := w.Close(); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}
