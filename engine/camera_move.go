package engine

import (
	"fmt"
	"math"
	"time"

	"github.com/mcbalaam/ebitter/tween"
)

type cameraView struct {
	x, y, zoom float64
}

// CameraMove tracks a single scripted move. It advances on the camera's update
// queue, independently of the camera's smooth-follow setting.
type CameraMove struct {
	camera   *Camera
	tween    *tween.Tween[cameraView]
	done     bool
	canceled bool
}

func (m *CameraMove) Done() bool     { return m.done }
func (m *CameraMove) Canceled() bool { return m.canceled }

// Cancel freezes this move at its current view; it never stops a newer move.
func (m *CameraMove) Cancel() {
	if m.done {
		return
	}
	m.done, m.canceled = true, true
	tween.Stop(m.tween)
	if m.camera.move == m {
		m.camera.move = nil
		m.camera.targetX, m.camera.targetY = m.camera.X, m.camera.Y
		m.camera.targetZoom = m.camera.Zoom
	}
}

func (c *Camera) cancelMove() {
	if c.move != nil {
		c.move.Cancel()
	}
}

// MoveTo replaces existing camera motion with one pan-and-zoom tween. Callers
// can await Done and distinguish interruption through Canceled. Non-positive
// zoom, non-finite coordinates and negative durations are rejected without
// interrupting the current move. A zero duration snaps immediately.
func (c *Camera) MoveTo(x, y, zoom float64, duration time.Duration, easing tween.EasingFunc) (*CameraMove, error) {
	if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) ||
		math.IsNaN(zoom) || math.IsInf(zoom, 0) || zoom <= 0 || duration < 0 {
		return nil, fmt.Errorf("camera: invalid move target or duration")
	}
	c.killTweens()
	c.targetX, c.targetY, c.targetZoom = x, y, zoom
	c.clampTargets()
	m := &CameraMove{camera: c}
	if duration == 0 {
		c.X, c.Y, c.Zoom = c.targetX, c.targetY, c.targetZoom
		m.done = true
		return m, nil
	}
	if easing == nil {
		easing = c.ease()
	}
	m.tween = tween.New(
		cameraView{c.X, c.Y, c.Zoom},
		cameraView{c.targetX, c.targetY, c.targetZoom},
		duration,
		func(v cameraView) {
			c.X, c.Y, c.Zoom = v.x, v.y, v.zoom
			c.clamp()
		},
		func(a, b cameraView, t float64) cameraView {
			return cameraView{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.zoom + (b.zoom-a.zoom)*t}
		},
	).SetEasing(easing).OnComplete(func() {
		m.done = true
		if c.move == m {
			c.move = nil
		}
	})
	c.move = m
	m.tween.ScheduleOn(c.updateQueue)
	return m, nil
}
