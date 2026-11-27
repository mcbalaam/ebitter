package scene

import (
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/mcbalaam/ebitter/events"
	"github.com/mcbalaam/ebitter/queues"
	"github.com/mcbalaam/ebitter/text"
)

type GameScene struct {
	BgColor color.Color
	runtime *Runtime
}

func NewGameScene() *GameScene {
	return &GameScene{
		BgColor: color.Black,
		runtime: NewRuntime(),
	}
}

func (s *GameScene) Runtime() *Runtime {
	if s.runtime == nil {
		s.runtime = NewRuntime()
	}
	return s.runtime
}

func (s *GameScene) Pause() {
	s.Runtime().Queues.Pause()
}

func (s *GameScene) Resume() {
	s.Runtime().Queues.Resume()
}

func (s *GameScene) Update(dt time.Duration) {
	s.Runtime().Queues.ExecuteUpdate(dt)
	s.Runtime().Queues.ExecuteDelete()
	if s.Runtime().Dialog.Active() {
		s.Runtime().Dialog.Update(dt)
	}
}

func (s *GameScene) Draw(screen *ebiten.Image) {
	screen.Fill(s.BgColor)
	s.Runtime().Queues.ExecuteDraw(screen)
}

// Runtime contains mutable services owned by one scene.
type Runtime struct {
	Queues  *queues.QueueSet
	Signals *events.SignalBus
	Dialog  *text.DialogManager
}

// NewRuntime creates scene-local queues, signal bus, and dialog state.
func NewRuntime() *Runtime {
	q := queues.NewQueueSet()
	dialog := text.NewDialogManager()
	dialog.Queues = q
	return &Runtime{
		Queues:  q,
		Signals: &events.SignalBus{},
		Dialog:  dialog,
	}
}

// RuntimeProvider is implemented by scenes that own scene-scoped services.
type RuntimeProvider interface {
	Runtime() *Runtime
}

// LifecycleScene receives stack activation changes from SceneManager.
type LifecycleScene interface {
	Pause()
	Resume()
}
