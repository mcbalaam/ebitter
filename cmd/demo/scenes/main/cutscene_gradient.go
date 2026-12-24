package mainscene

import (
	"fmt"
	"math"
	"time"

	"github.com/mcbalaam/ebitter/sequence"
	"gopkg.in/yaml.v3"
)

func decodeGradientStep(node *yaml.Node) (bool, gradientSettings, error) {
	var cfg struct {
		Visible  *bool    `yaml:"visible"`
		Height   *float64 `yaml:"height"`
		Opacity  *float64 `yaml:"opacity"`
		Travel   *float64 `yaml:"travel"`
		PeriodMS *int64   `yaml:"periodMS"`
	}
	settings := gradientSettings{height: 240, opacity: .2, travel: 30}
	if err := sequence.Decode(node, &cfg); err != nil {
		return false, settings, err
	}
	if cfg.Visible == nil {
		return false, settings, fmt.Errorf("gradient.visible must be specified")
	}
	if cfg.Height != nil {
		settings.height = *cfg.Height
	}
	if cfg.Opacity != nil {
		settings.opacity = *cfg.Opacity
	}
	if cfg.Travel != nil {
		settings.travel = *cfg.Travel
	}
	if !finite(settings.height) || settings.height <= 0 {
		return false, settings, fmt.Errorf("gradient.height must be finite and positive")
	}
	if !finite(settings.opacity) || settings.opacity < 0 || settings.opacity > 1 {
		return false, settings, fmt.Errorf("gradient.opacity must be between 0 and 1")
	}
	if !finite(settings.travel) || settings.travel < 0 || settings.height+settings.travel > math.MaxFloat32 {
		return false, settings, fmt.Errorf("gradient.travel must be finite, nonnegative and fit the drawing coordinates with height")
	}
	periodMS := int64(2400)
	if cfg.PeriodMS != nil {
		periodMS = *cfg.PeriodMS
	}
	if periodMS <= 0 || !millisecondsValid(periodMS) {
		return false, settings, fmt.Errorf("gradient.periodMS must be positive and fit in time.Duration")
	}
	settings.period = time.Duration(periodMS) * time.Millisecond
	return *cfg.Visible, settings, nil
}

func validateGradientStep(node *yaml.Node) error {
	_, _, err := decodeGradientStep(node)
	return err
}

func (s *demoScene) setBattleGradient(node *yaml.Node) (sequence.Operation, error) {
	visible, settings, err := decodeGradientStep(node)
	if err != nil {
		return nil, err
	}
	if !visible {
		if s.gradient != nil {
			s.gradient.visible = false
		}
		return nil, nil
	}
	if s.gradient == nil {
		s.gradient = newBattleGradient()
		s.Queues.Update.Schedule(s.gradient)
	}
	s.gradient.show(settings)
	return nil, nil
}
