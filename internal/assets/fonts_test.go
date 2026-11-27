//go:build !wasm

package assets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/goitalic"
)

func TestProcessFontsRebuildsAtRequestedScale(t *testing.T) {
	input, output := t.TempDir(), t.TempDir()
	const name = "italic"
	if err := os.WriteFile(filepath.Join(input, name+".ttf"), goitalic.TTF, 0600); err != nil {
		t.Fatal(err)
	}

	var previous FrameData
	for _, settings := range []struct{ size, dpi float64 }{{16, 144}, {32, 144}, {32, 288}} {
		if err := ProcessFonts(input, output, settings.size, settings.dpi); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(output, name, name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var sheet SpriteSheet
		if err := json.Unmarshal(data, &sheet); err != nil {
			t.Fatal(err)
		}
		data, err = os.ReadFile(filepath.Join(output, name, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		atlas, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if size := image.Pt(sheet.Meta.Size.W, sheet.Meta.Size.H); size != atlas.Bounds().Size() {
			t.Errorf("JSON size %v differs from PNG size %v", size, atlas.Bounds().Size())
		}

		frames := make(map[string]FrameData, len(sheet.Meta.FrameTags))
		for _, tag := range sheet.Meta.FrameTags {
			frames[tag.Name] = sheet.Frames[fmt.Sprintf("%s %d.aseprite", name, tag.From)]
		}
		if _, ok := frames["ӿ"]; ok {
			t.Error("unsupported rune ӿ was exported as .notdef")
		}
		for _, ch := range []string{"W", "j", "é", "ё", " "} {
			frame := frames[ch].Frame
			rect := image.Rect(frame.X, frame.Y, frame.X+frame.W, frame.Y+frame.H)
			if rect.Empty() || !rect.In(atlas.Bounds()) {
				t.Fatalf("glyph %q has invalid frame %v", ch, rect)
			}
			hasInk := false
			for y := rect.Min.Y; y < rect.Max.Y; y++ {
				for x := rect.Min.X; x < rect.Max.X; x++ {
					_, _, _, alpha := atlas.At(x, y).RGBA()
					hasInk = hasInk || alpha != 0
				}
			}
			if hasInk != (ch != " ") {
				t.Errorf("glyph %q: has ink = %t", ch, hasInk)
			}
		}

		wide := frames["W"]
		if wide.Advance <= 0 || frames[" "].Advance <= 0 {
			t.Fatal("W and space must both advance the pen")
		}
		if previous.Advance != 0 {
			if delta := wide.Advance - 2*previous.Advance; delta < -1 || delta > 1 {
				t.Errorf("W advance did not double at %+v: %d → %d", settings, previous.Advance, wide.Advance)
			}
			if delta := wide.Frame.W - 2*previous.Frame.W; delta < -2 || delta > 2 {
				t.Errorf("W bitmap width did not double at %+v: %d → %d", settings, previous.Frame.W, wide.Frame.W)
			}
			if delta := wide.Frame.H - 2*previous.Frame.H; delta < -2 || delta > 2 {
				t.Errorf("line height did not double at %+v: %d → %d", settings, previous.Frame.H, wide.Frame.H)
			}
		}
		previous = wide
	}
}
