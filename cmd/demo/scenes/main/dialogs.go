package mainscene

import (
	"image/color"

	"github.com/mcbalaam/ebitter/sound"
	"github.com/mcbalaam/ebitter/text"
)

type demoDialog struct {
	sound   string
	phrases []string
}

var demoDialogs = map[string]demoDialog{
	"sign_wall": {
		sound: sndText,
		phrases: []string{
			"* ( An old sign. )",
			"* ( No matter how hard you tried,$p300$n  you couldn't make out any words. )",
		},
	},
}

const sndText = "snd_text"
const (
	sndEnemyText = "snd_text3"
	sndSqueak    = "snd_squeak"
	sndSelect    = "snd_select"
)

func initDialogAudio(dialog *text.DialogManager) error {
	player, err := sound.NewSoundPlayer(44100)
	if err != nil {
		return err
	}
	for path, name := range map[string]string{
		"media/sound/snd_text.ogg":   sndText,
		"media/sound/snd_text3.ogg":  sndEnemyText,
		"media/sound/snd_squeak.ogg": sndSqueak,
		"media/sound/snd_select.ogg": sndSelect,
	} {
		if err := player.RegisterNewSound(path, name); err != nil {
			return err
		}
	}
	dialog.SoundPlayer = player
	dialog.CharSoundVolume = 0.25
	dialog.CharSoundEvery = 2
	dialog.CharPitchMin = 1.0
	dialog.CharPitchMax = 1.0
	return nil
}

const (
	textboxX   = 35
	textboxY   = 325
	textboxPad = 25
)

var dialogStyle = text.TextStyle{
	FontName:     "determination",
	StartX:       textboxX + textboxPad,
	StartY:       textboxY + textboxPad - 15,
	ScaleX:       0.25,
	ScaleY:       0.25,
	FontHeight:   130,
	LineSpacing:  10,
	DefaultDelay: 0.03,
	Color:        color.White,
	CharWidths:   map[string]int{" ": 60},
}

func battleDialogStyle() text.TextStyle {
	style := dialogStyle
	style.StartX = 60
	style.StartY = 260
	return style
}
