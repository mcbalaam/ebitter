package text

import (
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/mcbalaam/ebitter/queues"
	"github.com/mcbalaam/ebitter/sound"
)

type DialogManager struct {
	active         *TextDisplay
	queue          []dialogRequest
	ShowAllChecker func() bool
	AdvanceChecker func() bool
	SoundPlayer    *sound.SoundPlayer
	Queues         *queues.QueueSet

	// CharSoundVolume is the volume of each character's typing sound; <= 0
	// uses 0.5. CharPitchMin/Max optionally bound a random pitch multiplier
	// applied per character (e.g. 0.9 and 1.2 for subtle variation); when
	// CharPitchMax <= CharPitchMin the sound plays at its original pitch.
	CharSoundVolume float64
	// CharSoundEvery plays typing sound every N characters, starting with the
	// first character of each fragment. Values <= 1 preserve per-character sound.
	CharSoundEvery int
	CharPitchMin   float64
	CharPitchMax   float64
}

type dialogRequest struct {
	style     TextStyle
	text      string
	charSound string
}

func defaultShowAll() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyX)
}

func defaultAdvance() bool {
	return inpututil.IsKeyJustPressed(ebiten.KeyZ) ||
		inpututil.IsKeyJustPressed(ebiten.KeyEnter) ||
		inpututil.IsKeyJustPressed(ebiten.KeySpace)
}

var DefaultDialog = &DialogManager{
	ShowAllChecker: defaultShowAll,
	AdvanceChecker: defaultAdvance,
}

// NewDialogManager returns an independent dialog state machine with the
// standard keyboard controls. Configure its sound player and queue set as
// needed by the owning scene.
func NewDialogManager() *DialogManager {
	return &DialogManager{
		ShowAllChecker: defaultShowAll,
		AdvanceChecker: defaultAdvance,
	}
}

func (dm *DialogManager) Show(text string, style TextStyle, charSound string) {
	if dm.active == nil {
		dm.start(text, style, charSound)
	} else {
		dm.queue = append(dm.queue, dialogRequest{style: style, text: text, charSound: charSound})
	}
}

func (dm *DialogManager) Active() bool {
	return dm.active != nil
}

// SetVisible controls rendering without changing the active dialogue.
func (dm *DialogManager) SetVisible(visible bool) {
	if dm.active != nil {
		dm.active.Visible = visible
	}
}

// Clear destroys the active dialogue and drops queued dialogue requests.
func (dm *DialogManager) Clear() {
	if dm.active != nil {
		dm.active.Destroy()
		dm.active = nil
	}
	dm.queue = nil
}

func (dm *DialogManager) RevealedAll() bool {
	return dm.active != nil && dm.active.RevealedAll()
}

// ShowAll intentionally bypasses user-input protection, but reveals only the
// current fragment and preserves its authored automatic end deadline.
func (dm *DialogManager) ShowAll() {
	if dm.active != nil {
		dm.active.ShowAll()
	}
}

func (dm *DialogManager) Waiting() bool {
	return dm.active != nil && dm.active.Waiting()
}

func (dm *DialogManager) Update(dt time.Duration) {
	if dm.active == nil {
		dm.next()
		return
	}

	protected := dm.active.Unskippable()
	automatic := dm.active.Automatic()
	if !protected && dm.ShowAllChecker != nil && dm.ShowAllChecker() {
		if !dm.active.RevealedAll() {
			dm.active.ShowAll()
			if !automatic {
				return
			}
		}
	}

	advance := !automatic && (!protected || dm.active.Waiting()) &&
		dm.AdvanceChecker != nil && dm.AdvanceChecker()
	dm.active.Update(dt)
	if dm.active.IsComplete {
		dm.next()
		return
	}
	if advance && dm.active.RevealedAll() && dm.active.Advance() {
		dm.next()
	}
}

func (dm *DialogManager) start(text string, style TextStyle, charSound string) {
	td := NewTextDisplayOn(text, style, dm.Queues)
	if td == nil {
		return
	}
	td.CharSound = charSound
	td.CharSoundVolume = dm.CharSoundVolume
	td.CharSoundEvery = dm.CharSoundEvery
	td.CharPitchMin = dm.CharPitchMin
	td.CharPitchMax = dm.CharPitchMax
	td.SoundPlayer = dm.SoundPlayer
	dm.active = td
}

func (dm *DialogManager) next() {
	if dm.active != nil {
		dm.active.Destroy()
		dm.active = nil
	}
	if len(dm.queue) == 0 {
		return
	}
	req := dm.queue[0]
	dm.queue = dm.queue[1:]
	dm.start(req.text, req.style, req.charSound)
}
