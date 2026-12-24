package mainscene

import (
	"fmt"
	"io/fs"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mcbalaam/ebitter/assetfs"
	democomponents "github.com/mcbalaam/ebitter/cmd/demo/components"
	"github.com/mcbalaam/ebitter/engine"
	"github.com/mcbalaam/ebitter/sequence"
	"github.com/mcbalaam/ebitter/tween"
	"gopkg.in/yaml.v3"
)

type cameraStep struct {
	Center     []float64 `yaml:"center"`
	Zoom       *float64  `yaml:"zoom"`
	DurationMS int64     `yaml:"durationMS"`
	Easing     string    `yaml:"easing"`
}

type sayStep struct {
	Speaker string   `yaml:"speaker"`
	Lines   []string `yaml:"lines"`
}

type soundCall struct {
	Name   string   `yaml:"name"`
	Volume *float64 `yaml:"volume"`
}

func millisecondsValid(ms int64) bool {
	return ms >= 0 && ms <= math.MaxInt64/int64(time.Millisecond)
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func cutsceneEasing(name string) (tween.EasingFunc, error) {
	name = strings.TrimSpace(name)
	switch name {
	case "", "easeOutQuad":
		return tween.EaseOutQuad, nil
	case "easeOutQuint":
		return tween.EaseOutQuint, nil
	case "linear":
		return tween.Linear, nil
	case "easeInQuad":
		return tween.EaseInQuad, nil
	case "easeInOutQuad":
		return tween.EaseInOutQuad, nil
	case "easeOutExpo":
		return tween.EaseOutExpo, nil
	default:
		if strings.HasPrefix(name, "cubic-bezier(") && strings.HasSuffix(name, ")") {
			values := strings.Split(name[len("cubic-bezier("):len(name)-1], ",")
			if len(values) != 4 {
				return nil, fmt.Errorf("cubic-bezier requires four coordinates")
			}
			var points [4]float64
			for i, value := range values {
				coordinate, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
				if err != nil {
					return nil, fmt.Errorf("cubic-bezier coordinate %d: %w", i+1, err)
				}
				points[i] = coordinate
			}
			return tween.CubicBezier(points[0], points[1], points[2], points[3])
		}
		return nil, fmt.Errorf("unknown easing %q", name)
	}
}

func validateCameraStep(node *yaml.Node) error {
	var cfg cameraStep
	if err := sequence.Decode(node, &cfg); err != nil {
		return err
	}
	if cfg.Center == nil && cfg.Zoom == nil {
		return fmt.Errorf("center or zoom is required")
	}
	if cfg.Center != nil && (len(cfg.Center) != 2 || !finite(cfg.Center[0]) || !finite(cfg.Center[1])) {
		return fmt.Errorf("center must contain two finite coordinates")
	}
	if cfg.Zoom != nil && (!finite(*cfg.Zoom) || *cfg.Zoom <= 0) {
		return fmt.Errorf("zoom must be finite and positive")
	}
	if !millisecondsValid(cfg.DurationMS) {
		return fmt.Errorf("durationMS is out of range")
	}
	_, err := cutsceneEasing(cfg.Easing)
	return err
}

func (s *demoScene) validateSayStep(node *yaml.Node) error {
	var cfg sayStep
	if err := sequence.Decode(node, &cfg); err != nil {
		return err
	}
	if !slices.Contains(s.battle.Enemies, cfg.Speaker) {
		return fmt.Errorf("unknown enemy speaker %q", cfg.Speaker)
	}
	if len(cfg.Lines) == 0 {
		return fmt.Errorf("lines must not be empty")
	}
	for _, line := range cfg.Lines {
		if strings.TrimSpace(line) == "" {
			return fmt.Errorf("lines must not contain empty text")
		}
	}
	return nil
}

func validateSoundCall(node *yaml.Node) error {
	var cfg soundCall
	if err := sequence.Decode(node, &cfg); err != nil {
		return err
	}
	switch cfg.Name {
	case sndText, sndEnemyText, sndSqueak, sndSelect:
	default:
		return fmt.Errorf("unknown sound %q", cfg.Name)
	}
	if cfg.Volume != nil && (!finite(*cfg.Volume) || *cfg.Volume < 0 || *cfg.Volume > 1) {
		return fmt.Errorf("volume must be between 0 and 1")
	}
	return nil
}

// Registrations close over this scene, not package-wide mutable game state.
// Custom Go calls use exactly the same asynchronous operation contract as steps.
func (s *demoScene) cutsceneRegistry() (*sequence.Registry, error) {
	r := sequence.NewRegistry()
	if err := r.RegisterStep("camera", s.startCameraStep, validateCameraStep); err != nil {
		return nil, err
	}
	if err := r.RegisterStep("say", s.startSayStep, s.validateSayStep); err != nil {
		return nil, err
	}
	if err := r.RegisterStep("ui", s.setCutsceneUI, validateUIStep); err != nil {
		return nil, err
	}
	if err := r.RegisterStep("gradient", s.setBattleGradient, validateGradientStep); err != nil {
		return nil, err
	}
	if err := r.RegisterStep("iconState", s.startIconState, s.validateIconState); err != nil {
		return nil, err
	}
	if err := r.RegisterStep("move", s.startActorMove, s.validateActorMove); err != nil {
		return nil, err
	}
	if err := r.RegisterCall("sound.play", s.callSound, validateSoundCall); err != nil {
		return nil, err
	}
	return r, nil
}

func (s *demoScene) startCameraStep(node *yaml.Node) (sequence.Operation, error) {
	var cfg cameraStep
	if err := sequence.Decode(node, &cfg); err != nil {
		return nil, err
	}
	x, y, zoom := s.camera.X, s.camera.Y, s.camera.Zoom
	if cfg.Center != nil {
		x, y = cfg.Center[0], cfg.Center[1]
	}
	if cfg.Zoom != nil {
		zoom = *cfg.Zoom
	}
	easing, err := cutsceneEasing(cfg.Easing)
	if err != nil {
		return nil, err
	}
	move, err := s.camera.MoveTo(x, y, zoom, time.Duration(cfg.DurationMS)*time.Millisecond, easing)
	if err != nil {
		return nil, err
	}
	return &cameraOperation{move: move}, nil
}

type cameraOperation struct{ move *engine.CameraMove }

func (op *cameraOperation) Update(time.Duration) (bool, error) {
	if op.move.Canceled() {
		return false, fmt.Errorf("camera move interrupted")
	}
	return op.move.Done(), nil
}

func (op *cameraOperation) Cancel() { op.move.Cancel() }

func (s *demoScene) startSayStep(node *yaml.Node) (sequence.Operation, error) {
	var cfg sayStep
	if err := sequence.Decode(node, &cfg); err != nil {
		return nil, err
	}
	if s.Dialog.Active() {
		return nil, fmt.Errorf("dialog is already owned by another action")
	}
	for _, line := range cfg.Lines {
		s.Dialog.Show(line, enemyDialogStyle(), sndEnemyText)
	}
	s.cutsceneSpeaking = true
	return &sayOperation{scene: s}, nil
}

type sayOperation struct{ scene *demoScene }

func (op *sayOperation) Update(dt time.Duration) (bool, error) {
	op.scene.Dialog.Update(dt)
	done := !op.scene.Dialog.Active()
	if done {
		op.scene.cutsceneSpeaking = false
	}
	return done, nil
}

func (op *sayOperation) Cancel() {
	op.scene.Dialog.Clear()
	op.scene.cutsceneSpeaking = false
}

func (s *demoScene) callSound(node *yaml.Node) (sequence.Operation, error) {
	var cfg soundCall
	if err := sequence.Decode(node, &cfg); err != nil {
		return nil, err
	}
	volume := 0.5
	if cfg.Volume != nil {
		volume = *cfg.Volume
	}
	if s.Dialog.SoundPlayer == nil {
		return nil, fmt.Errorf("sound player is not initialized")
	}
	return nil, s.Dialog.SoundPlayer.PlaySound(cfg.Name, volume)
}

func (s *demoScene) startCutscene(id string, resume democomponents.BattlePhase) error {
	if s.cutscene != nil {
		return fmt.Errorf("a cutscene is already running")
	}
	if !fs.ValidPath(id) || id == "." {
		return fmt.Errorf("invalid cutscene id %q", id)
	}
	r, err := s.cutsceneRegistry()
	if err != nil {
		return err
	}
	f, err := assetfs.FS.Open("prototypes/cutscenes/" + id + ".yml")
	if err != nil {
		return err
	}
	defer f.Close()
	script, err := r.Load(f)
	if err != nil {
		return err
	}
	// Only seize control once every step has passed validation.
	s.Dialog.Clear()
	s.menuActive = false
	s.closeMenu()
	s.cutsceneUIWasHidden = s.uiHidden
	s.cutscene = script.NewRunner()
	s.cutsceneResume = resume
	s.battle.SetPhase(democomponents.BattlePhaseCutscene)
	s.syncSoulMode()
	s.syncButtonSelection()
	return nil
}

func (s *demoScene) updateCutscene(dt time.Duration) {
	done, err := s.cutscene.Update(dt)
	if err != nil {
		s.uiHidden = s.cutsceneUIWasHidden
		s.err = err
		s.cutscene = nil
		return
	}
	if done {
		s.uiHidden = s.cutsceneUIWasHidden
		s.cutscene = nil
		s.battle.SetPhase(s.cutsceneResume)
		s.syncButtonSelection()
	}
}
