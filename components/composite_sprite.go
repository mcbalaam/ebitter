package components

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/mcbalaam/ebitter/render"
	"gopkg.in/yaml.v3"
)

// SpritePart is one independently animated piece of a CompositeSprite.
// Offsets are in local pixels before the entity's scale and rotation.
type SpritePart struct {
	Icon    *render.AnimatedIcon
	OffsetX float64
	OffsetY float64
}

type namedSpritePart struct {
	name string
	SpritePart
}

// CompositeSprite draws named parts back to front in blueprint order, using
// the same entity Transform as the origin of every part.
type CompositeSprite struct {
	parts []namedSpritePart
}

func (*CompositeSprite) Type() string { return "compositeSprite" }

// Part returns the mutable pose of the named part, or nil if absent.
func (s *CompositeSprite) Part(name string) *SpritePart {
	for i := range s.parts {
		if s.parts[i].name == name {
			return &s.parts[i].SpritePart
		}
	}
	return nil
}

func (s *CompositeSprite) Update(_ *Entity, dt time.Duration) {
	for i := range s.parts {
		s.parts[i].Icon.Update(dt)
	}
}

func (s *CompositeSprite) Draw(e *Entity, screen *ebiten.Image) {
	t := e.Transform()
	if t == nil {
		return
	}
	var root ebiten.GeoM
	sx, sy := t.ScaleX, t.ScaleY
	if sx == 0 {
		sx = 1
	}
	if sy == 0 {
		sy = 1
	}
	root.Scale(sx, sy)
	root.Rotate(t.Rotation)
	root.Translate(t.X, t.Y)
	for i := range s.parts {
		part := &s.parts[i]
		x, y := root.Apply(part.OffsetX, part.OffsetY)
		part.Icon.Draw(screen, x, y, sx, sy, t.Rotation)
	}
}

type compositeSpriteConfig struct {
	Parts []struct {
		ID     string    `yaml:"id"`
		Icon   string    `yaml:"icon"`
		State  string    `yaml:"state"`
		Offset []float64 `yaml:"offset"`
	} `yaml:"parts"`
}

func (c *compositeSpriteConfig) validate() error {
	if len(c.Parts) == 0 {
		return fmt.Errorf("parts must not be empty")
	}
	seen := make(map[string]struct{}, len(c.Parts))
	for i, part := range c.Parts {
		if strings.TrimSpace(part.ID) == "" || strings.TrimSpace(part.Icon) == "" || part.State == "" {
			return fmt.Errorf("parts[%d] requires id, icon and state", i)
		}
		if _, ok := seen[part.ID]; ok {
			return fmt.Errorf("duplicate part id %q", part.ID)
		}
		seen[part.ID] = struct{}{}
		if part.Offset != nil && len(part.Offset) != 2 {
			return fmt.Errorf("part %q offset must contain two coordinates", part.ID)
		}
		for _, coord := range part.Offset {
			if math.IsNaN(coord) || math.IsInf(coord, 0) {
				return fmt.Errorf("part %q offset must be finite", part.ID)
			}
		}
	}
	return nil
}

func registerCompositeSprite() {
	registerBuiltin("compositeSprite", orderSprite, newCompositeSprite, func(node *yaml.Node) error {
		var cfg compositeSpriteConfig
		if err := strictConfig(func() *compositeSpriteConfig { return &cfg })(node); err != nil {
			return err
		}
		return cfg.validate()
	})
}

func newCompositeSprite(node *yaml.Node) (Component, error) {
	var cfg compositeSpriteConfig
	if err := decodeYAML(node, &cfg); err != nil {
		return nil, err
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	sprite := &CompositeSprite{parts: make([]namedSpritePart, len(cfg.Parts))}
	for i, spec := range cfg.Parts {
		icon, err := render.NewAnimatedIconFromPath(spritePath(spec.Icon), spec.State)
		if err != nil {
			return nil, fmt.Errorf("part %q: %w", spec.ID, err)
		}
		part := &sprite.parts[i]
		part.name, part.Icon = spec.ID, icon
		if len(spec.Offset) == 2 {
			part.OffsetX, part.OffsetY = spec.Offset[0], spec.Offset[1]
		}
	}
	return sprite, nil
}
