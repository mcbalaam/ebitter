package tween

import (
	"fmt"
	"math"
)

// CubicBezier constructs a CSS timing curve from (0,0) to (1,1). The X
// coordinates must be in [0,1]; Y coordinates may overshoot but must be finite.
// Elapsed progress is X: the curve parameter is solved before evaluating Y.
func CubicBezier(x1, y1, x2, y2 float64) (EasingFunc, error) {
	for _, v := range [...]float64{x1, y1, x2, y2} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("cubic-bezier: coordinates must be finite")
		}
	}
	if x1 < 0 || x1 > 1 || x2 < 0 || x2 > 1 {
		return nil, fmt.Errorf("cubic-bezier: X coordinates must be in [0,1]")
	}
	cx, cy := 3*x1, 3*y1
	bx, by := 3*x2-2*cx, 3*y2-2*cy
	ax, ay := 1-cx-bx, 1-cy-by
	return func(progress float64) float64 {
		if progress <= 0 {
			return 0
		}
		if progress >= 1 {
			return 1
		}
		u, lo, hi := progress, 0.0, 1.0
		// Newton converges quickly away from flat endpoints; retain a bracket
		// for bisection when the derivative is small or a step leaves the curve.
		for range 8 {
			x := ((ax*u+bx)*u + cx) * u
			if x == progress {
				return ((ay*u+by)*u + cy) * u
			}
			if x < progress {
				lo = u
			} else {
				hi = u
			}
			slope := (3*ax*u+2*bx)*u + cx
			if slope < 1e-7 {
				break
			}
			next := u - (x-progress)/slope
			if next <= lo || next >= hi {
				break
			}
			if math.Abs(next-u) <= 1e-12 {
				return ((ay*next+by)*next + cy) * next
			}
			u = next
		}
		for hi-lo > 1e-12 {
			u = (lo + hi) / 2
			x := ((ax*u+bx)*u + cx) * u
			if x == progress {
				break
			}
			if x < progress {
				lo = u
			} else {
				hi = u
			}
		}
		return ((ay*u+by)*u + cy) * u
	}, nil
}
