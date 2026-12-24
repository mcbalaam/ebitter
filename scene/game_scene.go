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
	Queues  *queues.QueueSet
	Signals *events.SignalBus
	Dialog  *text.DialogManager
}

// NewGameScene creates a scene with its own queues, signal bus and dialog manager.
func NewGameScene() *GameScene {
	q := queues.NewQueueSet()
	dialog := text.NewDialogManager()
	dialog.Queues = q
	return &GameScene{
		BgColor: color.Black,
		Queues:  q,
		Signals: &events.SignalBus{},
		Dialog:  dialog,
	}
}

func (s *GameScene) Pause() {
	s.Queues.Pause()
}

func (s *GameScene) Resume() {
	s.Queues.Resume()
}

func (s *GameScene) Update(dt time.Duration) {
	s.Queues.ExecuteUpdate(dt)
	s.Queues.ExecuteDelete()
	if s.Dialog.Active() {
		s.Dialog.Update(dt)
	}
}

func (s *GameScene) Draw(screen *ebiten.Image) {
	screen.Fill(s.BgColor)
	s.Queues.ExecuteDraw(screen)
}

// LifecycleScene receives stack activation changes from SceneManager
type LifecycleScene interface {
	Pause()
	Resume()
}
