package mainscene

import (
	"fmt"

	"github.com/mcbalaam/ebitter/sequence"
	"gopkg.in/yaml.v3"
)

func decodeUIStep(node *yaml.Node) (bool, error) {
	var cfg struct {
		Visible *bool `yaml:"visible"`
	}
	if err := sequence.Decode(node, &cfg); err != nil {
		return false, err
	}
	if cfg.Visible == nil {
		return false, fmt.Errorf("ui.visible must be specified")
	}
	return *cfg.Visible, nil
}

func validateUIStep(node *yaml.Node) error {
	_, err := decodeUIStep(node)
	return err
}

func (s *demoScene) setCutsceneUI(node *yaml.Node) (sequence.Operation, error) {
	visible, err := decodeUIStep(node)
	if err != nil {
		return nil, err
	}
	s.uiHidden = !visible
	return nil, nil
}
