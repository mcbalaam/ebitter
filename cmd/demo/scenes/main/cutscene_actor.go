package mainscene

import (
	"fmt"
	"time"

	"github.com/mcbalaam/ebitter/components"
	"github.com/mcbalaam/ebitter/render"
	"github.com/mcbalaam/ebitter/sequence"
	"github.com/mcbalaam/ebitter/tween"
	"gopkg.in/yaml.v3"
)

func (s *demoScene) resolveActor(target, part string) (*components.Entity, *components.SpritePart, error) {
	entity := s.enemyEntities[target]
	if entity == nil {
		return nil, nil, fmt.Errorf("unknown actor %q", target)
	}
	if part == "" {
		return entity, nil, nil
	}
	if sprite, ok := components.ComponentOf[*components.CompositeSprite](entity, "compositeSprite"); ok {
		if piece := sprite.Part(part); piece != nil {
			return entity, piece, nil
		}
	}
	return nil, nil, fmt.Errorf("actor %q has no sprite part %q", target, part)
}

type iconStateStep struct {
	Target string `yaml:"target"`
	Part   string `yaml:"part"`
	State  string `yaml:"state"`
}

func (s *demoScene) resolveIconState(node *yaml.Node) (*render.AnimatedIcon, string, error) {
	var cfg iconStateStep
	if err := sequence.Decode(node, &cfg); err != nil {
		return nil, "", err
	}
	entity, part, err := s.resolveActor(cfg.Target, cfg.Part)
	if err != nil {
		return nil, "", err
	}
	var icon *render.AnimatedIcon
	if part != nil {
		icon = part.Icon
	} else if sprite := entity.Sprite(); sprite != nil {
		icon = sprite.Icon
	}
	if icon == nil {
		return nil, "", fmt.Errorf("actor %q has no icon at this target (specify part for a composite sprite)", cfg.Target)
	}
	if icon.IconStates[cfg.State] == nil {
		return nil, "", fmt.Errorf("actor %q part %q has no icon state %q", cfg.Target, cfg.Part, cfg.State)
	}
	return icon, cfg.State, nil
}

func (s *demoScene) validateIconState(node *yaml.Node) error {
	_, _, err := s.resolveIconState(node)
	return err
}

func (s *demoScene) startIconState(node *yaml.Node) (sequence.Operation, error) {
	icon, state, err := s.resolveIconState(node)
	if err != nil {
		return nil, err
	}
	return nil, icon.SetIconState(state)
}

type actorPosition struct{ x, y *float64 }

type actorMoveStep struct {
	Target     string    `yaml:"target"`
	Part       string    `yaml:"part"`
	Position   []float64 `yaml:"position"`
	DurationMS int64     `yaml:"durationMS"`
	Easing     string    `yaml:"easing"`
}

func (s *demoScene) resolveActorMove(node *yaml.Node) (actorMoveStep, actorPosition, tween.EasingFunc, error) {
	var cfg actorMoveStep
	if err := sequence.Decode(node, &cfg); err != nil {
		return cfg, actorPosition{}, nil, err
	}
	if len(cfg.Position) != 2 || !finite(cfg.Position[0]) || !finite(cfg.Position[1]) {
		return cfg, actorPosition{}, nil, fmt.Errorf("position must contain two finite coordinates")
	}
	if !millisecondsValid(cfg.DurationMS) {
		return cfg, actorPosition{}, nil, fmt.Errorf("durationMS is out of range")
	}
	easing, err := cutsceneEasing(cfg.Easing)
	if err != nil {
		return cfg, actorPosition{}, nil, err
	}
	entity, part, err := s.resolveActor(cfg.Target, cfg.Part)
	if err != nil {
		return cfg, actorPosition{}, nil, err
	}
	if part != nil {
		return cfg, actorPosition{&part.OffsetX, &part.OffsetY}, easing, nil
	}
	t := entity.Transform()
	if t == nil {
		return cfg, actorPosition{}, nil, fmt.Errorf("actor %q has no transform", cfg.Target)
	}
	return cfg, actorPosition{&t.X, &t.Y}, easing, nil
}

func (s *demoScene) validateActorMove(node *yaml.Node) error {
	_, _, _, err := s.resolveActorMove(node)
	return err
}

func (s *demoScene) startActorMove(node *yaml.Node) (sequence.Operation, error) {
	cfg, position, easing, err := s.resolveActorMove(node)
	if err != nil {
		return nil, err
	}
	if _, busy := s.actorMoves[position]; busy {
		return nil, fmt.Errorf("actor %q part %q is already moving", cfg.Target, cfg.Part)
	}
	x, y := cfg.Position[0], cfg.Position[1]
	if cfg.DurationMS == 0 {
		*position.x, *position.y = x, y
		return nil, nil
	}
	if s.actorMoves == nil {
		s.actorMoves = make(map[actorPosition]struct{})
	}
	s.actorMoves[position] = struct{}{}
	return &actorMove{
		active: s.actorMoves, position: position, easing: easing,
		fromX: *position.x, fromY: *position.y, toX: x, toY: y,
		duration: time.Duration(cfg.DurationMS) * time.Millisecond,
	}, nil
}

type actorMove struct {
	active               map[actorPosition]struct{}
	position             actorPosition
	easing               tween.EasingFunc
	fromX, fromY          float64
	toX, toY              float64
	elapsed, duration     time.Duration
}

func (m *actorMove) Update(dt time.Duration) (bool, error) {
	if dt >= m.duration-m.elapsed {
		*m.position.x, *m.position.y = m.toX, m.toY
		m.Cancel()
		return true, nil
	}
	m.elapsed += dt
	p := m.easing(float64(m.elapsed) / float64(m.duration))
	*m.position.x = m.fromX + (m.toX-m.fromX)*p
	*m.position.y = m.fromY + (m.toY-m.fromY)*p
	return false, nil
}

func (m *actorMove) Cancel() { delete(m.active, m.position) }
