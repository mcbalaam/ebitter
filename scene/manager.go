package scene

import (
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

type Scene interface {
	Update(dt time.Duration)
	Draw(screen *ebiten.Image)
}

// SceneManager is a stack of scenes; the top scene is the active one
type SceneManager struct {
	stack      []Scene
	pending    Scene
	pendingPop bool
}

// Adds a new scene (to the top of the stack) and makes it active
func (sm *SceneManager) Push(s Scene) {
	if current := sm.Top(); current != nil {
		pause(current)
	}
	sm.stack = append(sm.stack, s)
	resume(s)
}

// Removes the top scene from the stack
func (sm *SceneManager) Pop() {
	if len(sm.stack) > 0 {
		pause(sm.stack[len(sm.stack)-1])
		sm.stack = sm.stack[:len(sm.stack)-1]
		resume(sm.Top())
	}
}

// Get the top scene from the stack
func (sm *SceneManager) Top() Scene {
	if len(sm.stack) == 0 {
		return nil
	}
	return sm.stack[len(sm.stack)-1]
}

// Replaces the current scene with `s`
func (sm *SceneManager) SwitchTo(s Scene) {
	if s == nil {
		return
	}
	sm.pending, sm.pendingPop = s, false
}

// Updates the active scene
func (sm *SceneManager) Update(dt time.Duration) {
	if s := sm.Top(); s != nil {
		s.Update(dt)
	}
}

func (sm *SceneManager) Draw(screen *ebiten.Image) {
	if s := sm.Top(); s != nil {
		s.Draw(screen)
	} else {
		screen.Fill(color.Black)
	}
}

// applyPending performs the queued stack mutation at full black.
func (sm *SceneManager) applyPending() {
	if sm.pendingPop {
		sm.Pop()
		sm.pendingPop = false
	}
	if sm.pending != nil {
		pause(sm.Top())
		if len(sm.stack) > 0 {
			sm.stack[len(sm.stack)-1] = sm.pending
		} else {
			sm.stack = append(sm.stack, sm.pending)
		}
		resume(sm.pending)
		sm.pending = nil
	}
}

func pause(s Scene) {
	if lifecycle, ok := s.(LifecycleScene); ok {
		lifecycle.Pause()
	}
}

func resume(s Scene) {
	if lifecycle, ok := s.(LifecycleScene); ok {
		lifecycle.Resume()
	}
}
