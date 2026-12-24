package tween

import (
	"math"
	"testing"
)

func TestCubicBezierSolvesTimeCoordinate(t *testing.T) {
	ease, err := CubicBezier(0, .8, .5, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Points on the parametric curve: elapsed time is X, not the parameter.
	for _, point := range [][2]float64{
		{0, 0}, {.0145, .2224}, {.0859375, .49375},
		{.3125, .8}, {.6328125, .95625}, {1, 1},
	} {
		if got := ease(point[0]); math.Abs(got-point[1]) > 1e-10 {
			t.Errorf("ease(%v) = %v, want %v", point[0], got, point[1])
		}
	}
}

func TestCubicBezierHandlesFlatStartAndOvershoot(t *testing.T) {
	ease, err := CubicBezier(0, 1, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := ease(1e-12); math.Abs(got-.000299970001) > 1e-10 {
		t.Fatalf("flat-start ease = %v, want .000299970001", got)
	}
	overshoot, err := CubicBezier(.5, 2, .5, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got := overshoot(.5); math.Abs(got-1.625) > 1e-10 {
		t.Fatalf("overshooting Y was clamped: got %v, want 1.625", got)
	}
}

func TestCubicBezierRejectsInvalidCoordinates(t *testing.T) {
	for _, points := range [][4]float64{
		{-.1, 0, .5, 1}, {0, 0, 1.1, 1},
		{math.NaN(), 0, .5, 1}, {0, math.Inf(1), .5, 1},
		{0, 0, .5, math.NaN()},
	} {
		if _, err := CubicBezier(points[0], points[1], points[2], points[3]); err == nil {
			t.Errorf("invalid coordinates accepted: %v", points)
		}
	}
}
