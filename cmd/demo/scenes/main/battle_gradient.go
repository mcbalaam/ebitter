package mainscene

import (
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/mcbalaam/ebitter/tween"
)

type gradientSettings struct {
	height  float64
	opacity float64
	travel  float64
	period  time.Duration // Full up-and-down cycle.
}

type battleGradient struct {
	visible  bool
	settings gradientSettings
	phase    time.Duration
	pixel    *ebiten.Image
	vertices [4]ebiten.Vertex
	indices  [6]uint16
}

func newBattleGradient() *battleGradient {
	g := &battleGradient{
		pixel:   ebiten.NewImage(1, 1),
		indices: [6]uint16{0, 1, 2, 1, 3, 2},
	}
	g.pixel.Fill(color.White)
	for i := range g.vertices {
		g.vertices[i] = ebiten.Vertex{SrcX: .5, SrcY: .5, ColorR: 1, ColorG: 1, ColorB: 1}
	}
	return g
}

func (g *battleGradient) show(settings gradientSettings) {
	g.settings = settings
	g.phase = 0
	g.visible = true
	g.vertices[2].ColorA = float32(settings.opacity)
	g.vertices[3].ColorA = float32(settings.opacity)
}

func (g *battleGradient) Update(dt time.Duration) {
	if !g.visible || dt <= 0 {
		return
	}
	// Preserve overshoot across cycles without overflowing phase + dt.
	step := dt % g.settings.period
	remaining := g.settings.period - g.phase
	if step >= remaining {
		g.phase = step - remaining
	} else {
		g.phase += step
	}
}

func (g *battleGradient) offsetY() float64 {
	progress := float64(g.phase) / float64(g.settings.period)
	if progress < .5 {
		progress *= 2
	} else {
		progress = 2 - progress*2
	}
	return -g.settings.travel * tween.EaseInOutCubic(progress)
}

func (g *battleGradient) Draw(screen *ebiten.Image) {
	if !g.visible {
		return
	}
	bounds := screen.Bounds()
	x0, x1 := float32(bounds.Min.X), float32(bounds.Max.X)
	y0 := float32(float64(bounds.Max.Y) - g.settings.height + g.offsetY())
	// Extend below the viewport so upward movement never exposes a black gap.
	y1 := y0 + float32(g.settings.height+g.settings.travel)
	g.vertices[0].DstX, g.vertices[0].DstY = x0, y0
	g.vertices[1].DstX, g.vertices[1].DstY = x1, y0
	g.vertices[2].DstX, g.vertices[2].DstY = x0, y1
	g.vertices[3].DstX, g.vertices[3].DstY = x1, y1
	// Straight-alpha white vertex colors interpolate from transparent at the
	// top to the configured opacity at the bottom. One reusable quad, no
	// per-frame texture generation or allocations.
	screen.DrawTriangles(g.vertices[:], g.indices[:], g.pixel, nil)
}
