//go:build !wasm

// Package assets provides build-time font rasterization (TTF -> spritesheet),
// used by cmd/fontgen via go:generate.
package assets

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

type FrameTag struct {
	Name      string `json:"name"`
	From      int    `json:"from"`
	To        int    `json:"to"`
	Direction string `json:"direction"`
	Color     string `json:"color"`
}

type FrameData struct {
	Frame struct {
		X int `json:"x"`
		Y int `json:"y"`
		W int `json:"w"`
		H int `json:"h"`
	} `json:"frame"`
	Rotated          bool `json:"rotated"`
	Trimmed          bool `json:"trimmed"`
	SpriteSourceSize struct {
		X int `json:"x"`
		Y int `json:"y"`
		W int `json:"w"`
		H int `json:"h"`
	} `json:"spriteSourceSize"`
	SourceSize struct {
		W int `json:"w"`
		H int `json:"h"`
	} `json:"sourceSize"`
	Duration int `json:"duration"`
	Advance  int `json:"advance"`
}

type MetaData struct {
	App     string `json:"app"`
	Version string `json:"version"`
	Image   string `json:"image"`
	Format  string `json:"format"`
	Size    struct {
		W int `json:"w"`
		H int `json:"h"`
	} `json:"size"`
	Scale     string        `json:"scale"`
	FrameTags []FrameTag    `json:"frameTags"`
	Layers    []interface{} `json:"layers"`
	Slices    []interface{} `json:"slices"`
}

type SpriteSheet struct {
	Frames map[string]FrameData `json:"frames"`
	Meta   MetaData             `json:"meta"`
}

type GlyphFrame struct {
	Index   int
	X       int
	Y       int
	Width   int
	Height  int
	Advance int
	// Image bounds are relative to the glyph's baseline before packing.
	Image image.Image
}

// ProcessFonts rebuilds the spritesheet for each TTF in inputDir at the given
// point size and DPI, writing PNG and Aseprite-style JSON files to outputDir.
func ProcessFonts(inputDir, outputDir string, sizePt, dpi float64) error {
	pixelsPerEm := sizePt * dpi / 72
	if !(sizePt > 0 && dpi > 0 && pixelsPerEm > 0) || math.IsInf(pixelsPerEm, 0) {
		return fmt.Errorf("font size and DPI must be positive and finite")
	}
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return err
	}
	files, err := os.ReadDir(inputDir)
	if err != nil {
		return fmt.Errorf("read font directory %q: %w", inputDir, err)
	}

	var wg sync.WaitGroup
	const maxWorkers = 4
	sem := make(chan struct{}, maxWorkers)
	errs := make([]error, len(files))
	seen := make(map[string]bool)

	for i, file := range files {
		ext := filepath.Ext(file.Name())
		if file.IsDir() || !strings.EqualFold(ext, ".ttf") {
			continue
		}

		fontPath := filepath.Join(inputDir, file.Name())
		fontName := strings.TrimSuffix(file.Name(), ext)
		fontOutputDir := filepath.Join(outputDir, fontName)

		if seen[fontName] {
			errs[i] = fmt.Errorf("duplicate font name %q", fontName)
			continue
		}
		seen[fontName] = true

		sem <- struct{}{}

		wg.Go(func() {
			defer func() { <-sem }()

			fmt.Printf("Preprocessing font: %s...\n", file.Name())
			if err := processTTFFont(fontPath, fontName, fontOutputDir, sizePt, dpi); err != nil {
				errs[i] = fmt.Errorf("process font %q: %w", file.Name(), err)
				return
			}
			fmt.Printf("Font processed: %s\n", fontName)
		})
	}

	wg.Wait()
	return errors.Join(errs...)
}

func processTTFFont(fontPath, fontName, outputDir string, sizePt, dpi float64) error {
	fontData, err := os.ReadFile(fontPath)
	if err != nil {
		return err
	}

	ttfFont, err := truetype.Parse(fontData)
	if err != nil {
		return err
	}

	face := truetype.NewFace(ttfFont, &truetype.Options{
		Size: sizePt, DPI: dpi,
		GlyphCacheEntries: 1, // Each glyph is rasterized once.
	})
	defer face.Close()

	metrics := face.Metrics()
	top, bottom := -metrics.Ascent.Ceil(), metrics.Descent.Ceil()
	var glyphFrames []GlyphFrame

	ranges := [...]struct{ start, end rune }{
		{0x0020, 0x007E}, // Basic Latin, excluding controls
		{0x00A0, 0x017F}, // Latin-1 Supplement and Latin Extended-A
		{0x0400, 0x04FF}, // Cyrillic
	}

	for _, r := range ranges {
		for ch := r.start; ch <= r.end; ch++ {
			if ttfFont.Index(ch) == 0 {
				continue // Do not export the font's .notdef glyph under this rune.
			}
			img, advance, err := renderGlyph(face, ch)
			if err != nil {
				return err
			}
			if img == nil {
				continue
			}
			bounds := img.Bounds()
			top, bottom = min(top, bounds.Min.Y), max(bottom, bounds.Max.Y)
			glyphFrames = append(glyphFrames, GlyphFrame{
				Index:   int(ch),
				Width:   bounds.Dx(),
				Advance: advance,
				Image:   img,
			})
		}
	}

	if len(glyphFrames) == 0 {
		return fmt.Errorf("no glyphs found")
	}

	spriteImg := arrangeGlyphs(glyphFrames, top, bottom)
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return err
	}

	pngPath := filepath.Join(outputDir, fontName+".png")
	pngFile, err := os.Create(pngPath)
	if err != nil {
		return err
	}
	err = png.Encode(pngFile, spriteImg)
	if err := errors.Join(err, pngFile.Close()); err != nil {
		return err
	}

	config := generateConfig(fontName, glyphFrames, spriteImg.Bounds().Size())

	jsonPath := filepath.Join(outputDir, fontName+".json")
	jsonFile, err := os.Create(jsonPath)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(jsonFile)
	encoder.SetIndent("", "  ")
	return errors.Join(encoder.Encode(config), jsonFile.Close())
}

func renderGlyph(face font.Face, ch rune) (image.Image, int, error) {
	bounds, mask, maskOrigin, advance, ok := face.Glyph(fixed.Point26_6{}, ch)
	if !ok {
		return nil, 0, fmt.Errorf("rasterize glyph %U", ch)
	}

	img := image.NewAlpha(bounds)
	minX, maxX := bounds.Max.X, bounds.Min.X
	for y := range bounds.Dy() {
		row := img.Pix[y*img.Stride:][:bounds.Dx()]
		for x := range row {
			_, _, _, alpha := mask.At(maskOrigin.X+x, maskOrigin.Y+y).RGBA()
			// Keep the atlas binary for pixel-art fonts.
			if alpha >= 0x8000 {
				row[x] = 0xff
				minX = min(minX, bounds.Min.X+x)
				maxX = max(maxX, bounds.Min.X+x+1)
			}
		}
	}
	if minX >= maxX {
		if unicode.IsSpace(ch) {
			return image.NewAlpha(image.Rect(0, 0, 1, 0)), advance.Round(), nil
		}
		return nil, 0, nil
	}
	return img.SubImage(image.Rect(minX, bounds.Min.Y, maxX, bounds.Max.Y)), advance.Round(), nil
}

func arrangeGlyphs(glyphFrames []GlyphFrame, top, bottom int) *image.RGBA {
	const (
		maxColumns = 16
		padding    = 1
	)
	cols := min(maxColumns, len(glyphFrames))
	rows := (len(glyphFrames) + cols - 1) / cols

	maxWidth := 0
	for _, gf := range glyphFrames {
		maxWidth = max(maxWidth, gf.Width)
	}
	lineHeight := bottom - top
	cellWidth, cellHeight := maxWidth+2*padding, lineHeight+2*padding
	sprite := image.NewRGBA(image.Rect(0, 0, cols*cellWidth, rows*cellHeight))
	for i := range glyphFrames {
		gf := &glyphFrames[i]
		gf.X = i%cols*cellWidth + padding
		gf.Y = i/cols*cellHeight + padding
		gf.Height = lineHeight

		ink := gf.Image.Bounds()
		dst := ink.Add(image.Pt(gf.X-ink.Min.X, gf.Y-top))
		draw.Draw(sprite, dst, gf.Image, ink.Min, draw.Src)
	}
	return sprite
}

func generateConfig(fontName string, frames []GlyphFrame, size image.Point) SpriteSheet {
	config := SpriteSheet{
		Frames: make(map[string]FrameData, len(frames)),
	}

	for i, frame := range frames {
		frameName := fmt.Sprintf("%s %d.aseprite", fontName, i)

		fd := FrameData{
			Rotated:  false,
			Trimmed:  false,
			Duration: 200,
			Advance:  frame.Advance,
		}

		fd.Frame.X = frame.X
		fd.Frame.Y = frame.Y
		fd.Frame.W = frame.Width
		fd.Frame.H = frame.Height

		fd.SpriteSourceSize.X = 0
		fd.SpriteSourceSize.Y = 0
		fd.SpriteSourceSize.W = frame.Width
		fd.SpriteSourceSize.H = frame.Height

		fd.SourceSize.W = frame.Width
		fd.SourceSize.H = frame.Height

		config.Frames[frameName] = fd
	}

	config.Meta.FrameTags = make([]FrameTag, len(frames))
	for i, frame := range frames {
		config.Meta.FrameTags[i] = FrameTag{
			Name:      string(rune(frame.Index)),
			From:      i,
			To:        i,
			Direction: "forward",
			Color:     "#000000ff",
		}
	}

	config.Meta.App = "http://www.aseprite.org/"
	config.Meta.Version = "1.3.17.2-dev"
	config.Meta.Image = fontName + ".png"
	config.Meta.Format = "RGBA8888"

	config.Meta.Size.W = size.X
	config.Meta.Size.H = size.Y
	config.Meta.Scale = "1"
	config.Meta.Layers = []interface{}{
		map[string]interface{}{
			"name":      "Layer 1",
			"opacity":   255,
			"blendMode": "normal",
		},
	}
	config.Meta.Slices = []interface{}{}

	return config
}
