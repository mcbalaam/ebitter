package text

import (
	"image/color"
	"math"
	"math/rand"
	"path"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/mcbalaam/ebitter/queues"
	"github.com/mcbalaam/ebitter/render"
	"github.com/mcbalaam/ebitter/sound"
)

var (
	// FontRoot is the assetfs directory fonts are loaded from. Each font is a
	// subdirectory in Aseprite format; the application must configure it.
	FontRoot string
	// Filter is the draw filter used for glyphs and baked text strings.
	Filter = ebiten.FilterNearest
)

type Glyph struct {
	Image  *ebiten.Image
	PosX   float64
	PosY   float64
	ScaleX float64
	ScaleY float64
	Tilt   float64
	Color  color.Color
}

func (g *Glyph) Draw(s *ebiten.Image) {
	op := &ebiten.DrawImageOptions{}
	op.Filter = Filter

	op.GeoM.Scale(g.ScaleX, g.ScaleY)
	op.GeoM.Rotate(g.Tilt)
	op.GeoM.Translate(math.Round(g.PosX), math.Round(g.PosY))

	if g.Color != nil {
		op.ColorScale.ScaleWithColor(g.Color)
	}
	s.DrawImage(g.Image, op)
}

type TextDisplay struct {
	textStr    *TextString
	Visible    bool
	Queues     *queues.QueueSet
	Commands   []DialogueCommand
	CmdIndex   int
	Displayed  []*Glyph
	IsComplete bool
	OnComplete func()
	CharSound  string
	// CharSoundVolume is the playback volume of CharSound. Values <= 0 use 0.5.
	CharSoundVolume float64
	// CharSoundEvery plays on the first character, then every N characters.
	// Values <= 1 play on every character. Cadence resets for each fragment.
	CharSoundEvery int
	// CharPitchMin/Max bound a random pitch multiplier applied to each
	// character sound. When CharPitchMax <= CharPitchMin (or Min <= 0) the
	// sound plays at its original pitch.
	CharPitchMin  float64
	CharPitchMax  float64
	SoundPlayer   *sound.SoundPlayer
	elapsed       float64
	waiting       bool
	skipSound     bool
	revealedAll   bool
	charSoundSkip int
}

// NewTextDisplay parses text into a timed reveal command list and schedules
// the display on the draw queue. Updates must be driven by the owner —
// DialogManager does this for dialog; standalone users should call Update(dt)
// (or schedule it on queues.DefaultUpdateQueue) themselves.
func NewTextDisplay(text string, style TextStyle) *TextDisplay {
	return NewTextDisplayOn(text, style, nil)
}

// NewTextDisplayOn creates a dialog display scheduled on q. A nil queue set
// uses the package-wide defaults.
func NewTextDisplayOn(text string, style TextStyle, q *queues.QueueSet) *TextDisplay {
	font := loadFont(style.FontName)
	if font == nil {
		return nil
	}

	td := &TextDisplay{
		textStr:   NewTextString(text, style.StartX, style.StartY, style),
		Visible:   true,
		Queues:    q,
		Displayed: make([]*Glyph, 0),
	}

	parser := &TextParser{
		Text:         text,
		StartX:       style.StartX,
		StartY:       style.StartY,
		ScaleX:       style.ScaleX,
		ScaleY:       style.ScaleY,
		FontHeight:   style.FontHeight,
		LineSpacing:  style.LineSpacing,
		Delay:        style.DefaultDelay,
		Font:         font,
		CharWidth:    style.CharWidths,
		CharSpacing:  style.CharSpacing,
		DefaultColor: style.Color,
	}
	td.Commands = parser.Parse()

	if style.Instant {
		td.ShowAll()
	}

	if q == nil {
		q = queues.DefaultQueueSet
	}
	td.Queues = q
	td.textStr.Queues = q
	q.Draw.ScheduleAt(td, queues.LayerText)

	return td
}

func loadFont(fontName string) *render.AnimatedIcon {
	if cached, ok := textStringFontCache.Load(fontName); ok {
		return cached.(*render.AnimatedIcon)
	}
	icon, err := render.NewAnimatedIconFromPath(path.Join(FontRoot, fontName), " ")
	if err != nil {
		return nil
	}
	textStringFontCache.Store(fontName, icon)
	return icon
}

// Fonts are shared by text displays. Read glyph frames without changing the
// current animation state; missing runes must not reuse the previous frame.
func glyphFrame(font *render.AnimatedIcon, char string) *render.Frame {
	if font == nil {
		return nil
	}
	state := font.IconStates[char]
	if state == nil || len(state.Frames) == 0 {
		return nil
	}
	return &state.Frames[0]
}

func glyphAdvance(frame *render.Frame) float64 {
	if frame == nil {
		return 0
	}
	if frame.Advance > 0 {
		return frame.Advance
	}
	return float64(frame.Image.Bounds().Dx())
}

func (t *TextDisplay) shouldPlayCharSound() bool {
	if t.skipSound || t.CharSound == "" || t.SoundPlayer == nil {
		return false
	}
	if t.charSoundSkip > 0 {
		t.charSoundSkip--
		return false
	}
	t.charSoundSkip = max(t.CharSoundEvery, 1) - 1
	return true
}

// playCharSound plays the per-character typing sound, optionally with a random
// pitch in [CharPitchMin, CharPitchMax].
func (t *TextDisplay) playCharSound() {
	volume := t.CharSoundVolume
	if volume <= 0 {
		volume = 0.5
	}
	if t.CharPitchMin > 0 && t.CharPitchMax > t.CharPitchMin {
		pitch := t.CharPitchMin + rand.Float64()*(t.CharPitchMax-t.CharPitchMin)
		_ = t.SoundPlayer.PlayVariable(t.CharSound, volume, pitch)
		return
	}
	_ = t.SoundPlayer.PlaySound(t.CharSound, volume)
}

func (t *TextDisplay) revealChar(cmd DialogueCommand) {
	if t.shouldPlayCharSound() {
		t.playCharSound()
	}
	frame := glyphFrame(loadFont(t.textStr.Style.FontName), cmd.Char)
	if frame == nil {
		return
	}
	glyph := &Glyph{
		Image:  frame.Image,
		PosX:   cmd.X,
		PosY:   cmd.Y,
		ScaleX: t.textStr.Style.ScaleX,
		ScaleY: t.textStr.Style.ScaleY,
		Color:  cmd.Color,
	}
	t.Displayed = append(t.Displayed, glyph)
}

// ShowAll reveals only the current fragment. Automatic end commands retain
// their absolute authored deadlines, including any remaining typing and $p
// time; revealing early never jumps into a later fragment.
func (t *TextDisplay) ShowAll() {
	if t.IsComplete || t.revealedAll {
		return
	}
	t.skipSound = true
	for t.CmdIndex < len(t.Commands) {
		cmd := t.Commands[t.CmdIndex]
		if cmd.Type == CmdEnd || cmd.Type == CmdEndNoWait || cmd.Type == CmdWait {
			break
		}
		if cmd.Type == CmdChar {
			t.revealChar(cmd)
		}
		t.CmdIndex++
	}
	t.skipSound = false
	t.revealedAll = true
	t.waiting = t.Automatic() || (t.CmdIndex < len(t.Commands) && t.Commands[t.CmdIndex].Type == CmdWait)
}

// Unskippable reports the policy of the current fragment, even before its
// first character has been updated.
func (t *TextDisplay) Unskippable() bool {
	if len(t.Commands) == 0 {
		return false
	}
	i := t.CmdIndex
	if i >= len(t.Commands) {
		i = len(t.Commands) - 1
	}
	return t.Commands[i].Unskippable
}

// Automatic reports whether an authored $e or $f terminates this fragment.
func (t *TextDisplay) Automatic() bool {
	if len(t.Commands) == 0 {
		return false
	}
	i := t.CmdIndex
	if i >= len(t.Commands) {
		i = len(t.Commands) - 1
	}
	return t.Commands[i].Automatic
}

func (t *TextDisplay) complete() {
	t.Displayed = t.Displayed[:0]
	t.IsComplete = true
	t.revealedAll = true
	t.waiting = false
	if t.OnComplete != nil {
		t.OnComplete()
	}
}

// Advance accepts manual confirmation. It returns true only when the entire
// request finishes; crossing an internal $w leaves the next fragment untyped.
func (t *TextDisplay) Advance() bool {
	if t.IsComplete {
		return true
	}
	if !t.revealedAll || t.Automatic() {
		return false
	}
	if t.CmdIndex < len(t.Commands) && t.Commands[t.CmdIndex].Type == CmdWait {
		// Discard time spent waiting for input, and skip any remaining typing
		// delay when this fragment was revealed instantly with X.
		t.elapsed = t.Commands[t.CmdIndex].TriggerAt
		t.CmdIndex++
		t.Displayed = t.Displayed[:0]
		t.revealedAll, t.waiting = false, false
		t.charSoundSkip = 0
		if t.CmdIndex < len(t.Commands) {
			return false
		}
	}
	t.complete()
	return true
}

func (t *TextDisplay) Update(deltaTime time.Duration) {
	if t.IsComplete || (t.revealedAll && !t.Automatic()) {
		return
	}

	t.elapsed += deltaTime.Seconds()

	for t.CmdIndex < len(t.Commands) {
		cmd := t.Commands[t.CmdIndex]
		if cmd.TriggerAt > t.elapsed {
			t.waiting = cmd.Type == CmdEnd || cmd.Type == CmdEndNoWait
			t.revealedAll = t.waiting
			break
		}

		if cmd.Type == CmdWait {
			t.revealedAll, t.waiting = true, true
			return
		}

		if cmd.Type == CmdEnd {
			t.CmdIndex++
			t.Displayed = t.Displayed[:0]
			t.revealedAll = false
			t.waiting = false
			t.charSoundSkip = 0
			if t.CmdIndex >= len(t.Commands) {
				t.complete()
			}
			// A fragment transition never updates the newly opened fragment
			// in the same frame that consumed input for the previous one.
			return
		}

		if cmd.Type == CmdEndNoWait {
			t.CmdIndex++
			t.complete()
			return
		}

		if cmd.Type == CmdChar {
			t.revealChar(cmd)
		}
		t.CmdIndex++
	}

	if t.CmdIndex >= len(t.Commands) && !t.revealedAll {
		t.revealedAll = true
		t.waiting = false
	}
}

func (t *TextDisplay) Draw(s *ebiten.Image) {
	if !t.Visible {
		return
	}
	for _, glyph := range t.Displayed {
		glyph.Draw(s)
	}
}

func (t *TextDisplay) RevealedAll() bool { return t.revealedAll }
func (t *TextDisplay) Waiting() bool     { return t.waiting }

func (t *TextDisplay) Destroy() {
	q := t.Queues
	if q == nil {
		q = queues.DefaultQueueSet
	}
	q.Draw.Unschedule(t)
	q.Update.Unschedule(t)
	t.Displayed = nil
	t.Commands = nil
}
