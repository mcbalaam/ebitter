package text

import (
	"image/color"
	"strconv"

	"github.com/mcbalaam/ebitter/render"
)

type CommandType int

const (
	CmdChar CommandType = iota
	CmdEnd
	CmdEndNoWait
	CmdWait
)

type DialogueCommand struct {
	Type        CommandType
	Char        string
	Color       color.Color
	X           float64
	Y           float64
	TriggerAt   float64
	Unskippable bool
	Automatic   bool
}

type TextParser struct {
	Text         string
	StartX       float64
	StartY       float64
	ScaleX       float64
	ScaleY       float64
	FontHeight   float64
	LineSpacing  float64
	Delay        float64
	Font         *render.AnimatedIcon
	CharWidth    map[string]int
	CharSpacing  float64
	DefaultColor color.Color
}

func (p *TextParser) Parse() []DialogueCommand {
	runes := []rune(p.Text)
	var cmds []DialogueCommand

	currentTime := 0.0
	curX := p.StartX
	curY := p.StartY
	curColor := p.DefaultColor
	if curColor == nil {
		curColor = color.White
	}
	curDelay := p.Delay
	fragmentStart := 0
	unskippable := false

	spaceWidth := glyphAdvance(glyphFrame(p.Font, " "))
	if spaceWidth == 0 {
		spaceWidth = 20
	} else if override := p.CharWidth[" "]; override != 0 {
		spaceWidth = float64(override)
	}

	i := 0
	for i < len(runes) {
		if runes[i] == '$' && i+1 < len(runes) {
			cmdChar := runes[i+1]
			i += 2

			switch cmdChar {
			case 'p':
				valStr := ""
				for i < len(runes) && runes[i] >= '0' && runes[i] <= '9' {
					valStr += string(runes[i])
					i++
				}
				ms, _ := strconv.Atoi(valStr)
				currentTime += float64(ms) / 1000.0

			case 'c':
				if i+6 <= len(runes) {
					hexStr := string(runes[i : i+6])
					i += 6
					r, errR := strconv.ParseUint(hexStr[0:2], 16, 8)
					g, errG := strconv.ParseUint(hexStr[2:4], 16, 8)
					b, errB := strconv.ParseUint(hexStr[4:6], 16, 8)
					if errR == nil && errG == nil && errB == nil {
						curColor = color.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
					}
				}

			case 's':
				if i >= len(runes) || runes[i] < '0' || runes[i] > '9' {
					if !unskippable {
						unskippable = true
						for j := fragmentStart; j < len(cmds); j++ {
							cmds[j].Unskippable = true
						}
					}
					continue
				}
				valStr := ""
				for i < len(runes) && runes[i] >= '0' && runes[i] <= '9' {
					valStr += string(runes[i])
					i++
				}
				ms, _ := strconv.Atoi(valStr)
				curDelay = float64(ms) / 1000.0

			case 'n':
				curX = p.StartX
				curY += (p.FontHeight + p.LineSpacing) * p.ScaleY

			case 'e', 'w':
				kind := CmdEnd
				if cmdChar == 'w' {
					kind = CmdWait
				}
				cmds = append(cmds, DialogueCommand{
					Type: kind, TriggerAt: currentTime, Unskippable: unskippable,
				})
				if cmdChar == 'e' {
					for j := fragmentStart; j < len(cmds); j++ {
						cmds[j].Automatic = true
					}
				}
				fragmentStart = len(cmds)
				unskippable = false
				curX, curY = p.StartX, p.StartY
			case 'f':
				cmds = append(cmds, DialogueCommand{
					Type: CmdEndNoWait, TriggerAt: currentTime, Unskippable: unskippable,
				})
				for j := fragmentStart; j < len(cmds); j++ {
					cmds[j].Automatic = true
				}
				return cmds
			}
			continue
		}

		char := string(runes[i])
		charWidth := float64(p.CharWidth[char])
		if charWidth == 0 {
			charWidth = glyphAdvance(glyphFrame(p.Font, char))
		}
		if charWidth == 0 {
			charWidth = spaceWidth
		}

		cmds = append(cmds, DialogueCommand{
			Type:        CmdChar,
			Char:        char,
			Color:       curColor,
			X:           curX,
			Y:           curY,
			TriggerAt:   currentTime,
			Unskippable: unskippable,
		})

		currentTime += curDelay
		spacing := p.CharSpacing
		if spacing == 0 {
			spacing = 2
		}
		curX += (charWidth + spacing) * p.ScaleX
		i++
	}

	return cmds
}
