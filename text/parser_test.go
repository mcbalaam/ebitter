package text

import (
	"image/color"
	"testing"
)

func TestParserMarkupCommands(t *testing.T) {
	p := &TextParser{
		Text:         "Hi $p500$cff0000!$n2",
		StartX:       10,
		StartY:       20,
		ScaleX:       1,
		ScaleY:       1,
		FontHeight:   24,
		LineSpacing:  10,
		Delay:        0.1,
		CharWidth:    make(map[string]int),
		DefaultColor: color.White,
	}
	cmds := p.Parse()

	if len(cmds) != 5 {
		t.Fatalf("expected 5 commands, got %d: %+v", len(cmds), cmds)
	}
	if cmds[0].Char != "H" || cmds[0].X != 10 || cmds[0].Y != 20 {
		t.Errorf("first char misplaced: %+v", cmds[0])
	}
	if cmds[3].Char != "!" || cmds[3].Color != (color.RGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Errorf("color not applied: %+v", cmds[3])
	}
	if cmds[4].Char != "2" || cmds[4].Y <= 20 {
		t.Errorf("newline not applied: %+v", cmds[4])
	}
}

func TestParserInvalidColorKeepsPrevious(t *testing.T) {
	p := &TextParser{
		Text:         "A$cZZZZZZB",
		StartX:       0,
		StartY:       0,
		ScaleX:       1,
		ScaleY:       1,
		Delay:        0,
		CharWidth:    make(map[string]int),
		DefaultColor: color.White,
	}
	cmds := p.Parse()
	if len(cmds) != 2 {
		t.Fatalf("expected 2 commands, got %d", len(cmds))
	}
	if cmds[0].Char != "A" || cmds[1].Char != "B" {
		t.Fatalf("unexpected chars: %+v, %+v", cmds[0], cmds[1])
	}
	if cmds[1].Color != color.White {
		t.Errorf("invalid hex should keep previous color, got %v", cmds[1].Color)
	}
}

func TestParserPauseAdvancesTrigger(t *testing.T) {
	p := &TextParser{
		Text:         "AB$p1000C",
		StartX:       0,
		StartY:       0,
		ScaleX:       1,
		ScaleY:       1,
		Delay:        0.1,
		CharWidth:    make(map[string]int),
		DefaultColor: color.White,
	}
	cmds := p.Parse()
	if len(cmds) != 3 {
		t.Fatalf("expected 3 commands, got %d", len(cmds))
	}
	if cmds[2].TriggerAt < 1.1 {
		t.Errorf("pause not applied to trigger time: %f", cmds[2].TriggerAt)
	}
}

func TestParserCharWidthOverride(t *testing.T) {
	p := &TextParser{
		Text:      "A B",
		StartX:    0,
		StartY:    0,
		ScaleX:    1,
		ScaleY:    1,
		Delay:     0,
		CharWidth: map[string]int{" ": 100, "B": 50},
	}
	cmds := p.Parse()
	if len(cmds) != 3 {
		t.Fatalf("expected 3 commands, got %d", len(cmds))
	}
	// No font: fallback width 20 applies only to chars without an override.
	if cmds[1].X != 20+2 {
		t.Errorf("space should start after A (fallback 20 + spacing 2), got %f", cmds[1].X)
	}
	if cmds[2].X != 20+2+100+2 {
		t.Errorf("space override not applied: B at %f", cmds[2].X)
	}
}

func TestParserEndMarkers(t *testing.T) {
	p := &TextParser{
		Text:         "A$eB$f",
		StartX:       0,
		StartY:       0,
		ScaleX:       1,
		ScaleY:       1,
		Delay:        0,
		CharWidth:    make(map[string]int),
		DefaultColor: color.White,
	}
	cmds := p.Parse()
	if len(cmds) != 4 {
		t.Fatalf("expected 4 commands, got %d: %+v", len(cmds), cmds)
	}
	if cmds[0].Type != CmdChar || cmds[1].Type != CmdEnd || cmds[2].Type != CmdChar || cmds[3].Type != CmdEndNoWait {
		t.Errorf("unexpected command types: %+v", cmds)
	}
}

func TestParserFragmentPoliciesAndLayoutReset(t *testing.T) {
	p := TextParser{
		Text:   "A$n$sB$p200$eC$e",
		StartX: 10, StartY: 20,
		ScaleX: 1, ScaleY: 1,
		FontHeight: 8, Delay: 0.1,
		CharWidth: map[string]int{"A": 4, "B": 4, "C": 4},
	}
	cmds := p.Parse()
	if len(cmds) != 5 {
		t.Fatalf("expected two fragments, got %+v", cmds)
	}
	for i := range 3 {
		if !cmds[i].Unskippable || !cmds[i].Automatic {
			t.Fatalf("bare $s must protect the entire current fragment before execution: %+v", cmds[i])
		}
	}
	if cmds[1].Y != 28 || cmds[3].X != 10 || cmds[3].Y != 20 {
		t.Fatalf("$e did not reset fragment layout: %+v", cmds)
	}
	for i := 3; i < len(cmds); i++ {
		if cmds[i].Unskippable || !cmds[i].Automatic {
			t.Fatalf("fragment policy did not reset after $e: %+v", cmds[i])
		}
	}
	if cmds[2].TriggerAt < 0.399 || cmds[2].TriggerAt > 0.401 || cmds[3].TriggerAt != cmds[2].TriggerAt {
		t.Fatalf("fragment deadlines did not retain the absolute authored pause: %+v", cmds)
	}
}

func TestParserNumericSpeedRemainsDistinctFromProtection(t *testing.T) {
	p := TextParser{
		Text:      "A$s25BC$e$sD$s0E",
		Delay:     0.1,
		CharWidth: map[string]int{"A": 1, "B": 1, "C": 1, "D": 1, "E": 1},
	}
	cmds := p.Parse()
	if len(cmds) != 6 {
		t.Fatalf("unexpected speed/protection commands: %+v", cmds)
	}
	if cmds[1].TriggerAt < 0.099 || cmds[1].TriggerAt > 0.101 ||
		cmds[2].TriggerAt < 0.124 || cmds[2].TriggerAt > 0.126 {
		t.Fatalf("$sNN no longer sets numeric typing speed: %+v", cmds)
	}
	for i := range 4 {
		if cmds[i].Unskippable {
			t.Fatal("numeric speed accidentally made its fragment unskippable")
		}
	}
	if !cmds[4].Unskippable || !cmds[5].Unskippable || cmds[4].Automatic || cmds[5].Automatic {
		t.Fatal("bare $s did not protect the final manual fragment")
	}
	if cmds[5].TriggerAt < 0.174 || cmds[5].TriggerAt > 0.176 {
		t.Fatalf("numeric speed after bare protection was not preserved: %+v", cmds)
	}
}

func TestParserFinishEndsWholeDisplay(t *testing.T) {
	p := TextParser{Text: "$sA$fB$e", CharWidth: map[string]int{"A": 1, "B": 1}}
	cmds := p.Parse()
	if len(cmds) != 2 || cmds[1].Type != CmdEndNoWait || !cmds[0].Automatic || !cmds[1].Unskippable {
		t.Fatalf("$f did not terminate the whole display: %+v", cmds)
	}
}
