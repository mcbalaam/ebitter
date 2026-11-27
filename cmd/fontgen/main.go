package main

import (
	"flag"
	"log"

	"github.com/mcbalaam/ebitter/internal/assets"
)

func main() {
	fonts := flag.String("fonts", "", "directory containing TTF fonts")
	output := flag.String("output", "", "directory for generated sprite sheets")
	size := flag.Float64("size", 32, "font size in points")
	dpi := flag.Float64("dpi", 288, "rasterization resolution in dots per inch")
	flag.Parse()
	if *fonts == "" || *output == "" {
		log.Fatal("both -fonts and -output are required")
	}
	if err := assets.ProcessFonts(*fonts, *output, *size, *dpi); err != nil {
		log.Fatal(err)
	}
}
