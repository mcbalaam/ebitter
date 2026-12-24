package mainscene

import (
	"math"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestBattleGradientUsesCubicEaseForBothDirections(t *testing.T) {
	g := &battleGradient{}
	g.show(gradientSettings{height: 240, opacity: .2, travel: 30, period: 2400 * time.Millisecond})
	for _, point := range []struct {
		dt time.Duration
		y  float64
	}{
		{0, 0}, {300 * time.Millisecond, -1.875},
		{300 * time.Millisecond, -15}, {600 * time.Millisecond, -30},
		{600 * time.Millisecond, -15}, {300 * time.Millisecond, -1.875},
		{300 * time.Millisecond, 0},
	} {
		g.Update(point.dt)
		if math.Abs(g.offsetY()-point.y) > 1e-10 {
			t.Fatalf("pulse offset = %v, want %v", g.offsetY(), point.y)
		}
	}
	g.Update(5*2400*time.Millisecond + 300*time.Millisecond)
	if math.Abs(g.offsetY()+1.875) > 1e-10 {
		t.Fatal("a long update must preserve the residual cycle time")
	}
	g.visible = false
	g.Update(time.Second)
	if math.Abs(g.offsetY()+1.875) > 1e-10 {
		t.Fatal("a hidden gradient must not keep animating")
	}
}

func TestBattleGradientDrawsTransparentWhiteWithoutBottomGap(t *testing.T) {
	g := newBattleGradient()
	t.Cleanup(g.pixel.Deallocate)
	g.show(gradientSettings{height: 240, opacity: .2, travel: 30, period: 2400 * time.Millisecond})
	screen := ebiten.NewImage(640, 480)
	t.Cleanup(screen.Deallocate)
	for _, top := range []float32{240, 210} {
		g.Draw(screen)
		if g.vertices[0].DstY != top || g.vertices[1].DstY != top || g.vertices[2].DstY < 480 || g.vertices[3].DstY < 480 {
			t.Fatal("moving the gradient must keep the full bottom edge covered")
		}
		if g.vertices[0].DstX != 0 || g.vertices[1].DstX != 640 || g.vertices[2].DstX != 0 || g.vertices[3].DstX != 640 {
			t.Fatal("the gradient must span the viewport width")
		}
		for i, vertex := range g.vertices {
			if vertex.ColorR != 1 || vertex.ColorG != 1 || vertex.ColorB != 1 {
				t.Fatal("the gradient must be neutral white, not tinted")
			}
			if i < 2 && vertex.ColorA != 0 || i >= 2 && math.Abs(float64(vertex.ColorA)-.2) > 1e-7 {
				t.Fatal("the gradient must fade from transparent at the top to visible white at the bottom")
			}
		}
		g.Update(1200 * time.Millisecond)
	}
}
