package mainscene

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/mcbalaam/ebitter/assetfs"
	democomponents "github.com/mcbalaam/ebitter/cmd/demo/components"
	"github.com/mcbalaam/ebitter/engine"
	"github.com/mcbalaam/ebitter/scene"
	"github.com/mcbalaam/ebitter/sequence"
	"github.com/mcbalaam/ebitter/text"
	"gopkg.in/yaml.v3"
)

func cutsceneTestScene(t *testing.T) *demoScene {
	t.Helper()
	previousFS, previousRoot := assetfs.FS, text.FontRoot
	assetfs.SetFS(os.DirFS("../.."))
	text.FontRoot = "media/sprites"
	t.Cleanup(func() { assetfs.SetFS(previousFS); text.FontRoot = previousRoot })
	s := &demoScene{
		GameScene: scene.NewGameScene(), camera: engine.NewCamera(), input: newDemoInput(),
		battle: &democomponents.BattleController{
			Phase: democomponents.BattlePhaseCutscene, Enemies: []string{"trainingDummy"},
		},
		cutsceneResume: democomponents.BattlePhaseCommandSelect,
	}
	s.camera.SetZoomLimits(1, 3)
	s.camera.SetUpdateQueue(s.Queues.Update)
	s.Dialog.ShowAllChecker = s.dialogueXPressed
	s.Dialog.AdvanceChecker = s.dialogueAdvancePressed
	t.Cleanup(s.Dialog.Clear)
	return s
}

func TestCutsceneProtectsDialogueAndWaitsForFinalCamera(t *testing.T) {
	s := cutsceneTestScene(t)
	r, err := s.cutsceneRegistry()
	if err != nil {
		t.Fatal(err)
	}
	script, err := r.Load(strings.NewReader(`id: intro
steps:
  - camera: {zoom: 2, durationMS: 100}
  - say:
      speaker: trainingDummy
      lines: ["$sA$p200$e", "$sB$p200$e"]
  - camera: {zoom: 1, durationMS: 100}
`))
	if err != nil {
		t.Fatal(err)
	}
	s.cutscene = script.NewRunner()
	s.input.justPress = map[ebiten.Key]bool{ebiten.KeyX: true, ebiten.KeyZ: true}
	s.updateCutscene(0)
	s.Queues.ExecuteUpdate(100 * time.Millisecond)
	s.updateCutscene(0)
	if s.camera.Zoom != 2 || !s.cutsceneSpeaking || !s.Dialog.Active() {
		t.Fatal("first camera must finish before dialogue begins")
	}
	s.updateCutscene(100 * time.Millisecond)
	if !s.Dialog.Active() || !s.cutsceneSpeaking || s.battle.Phase != democomponents.BattlePhaseCutscene {
		t.Fatal("X/Z must not bypass the protected dialogue's pause")
	}
	for range 20 {
		s.Queues.ExecuteUpdate(50 * time.Millisecond)
		s.updateCutscene(50 * time.Millisecond)
		if s.cutscene == nil {
			break
		}
		if !s.cutsceneSpeaking && s.camera.Zoom == 2 {
			if s.battle.Phase != democomponents.BattlePhaseCutscene {
				t.Fatal("dialogue completion must not unlock the player's turn before the camera returns")
			}
		}
	}
	if s.err != nil || s.cutscene != nil || s.battle.Phase != democomponents.BattlePhaseCommandSelect || s.camera.Zoom != 1 {
		t.Fatalf("intro did not finish at command selection: err=%v phase=%q zoom=%v", s.err, s.battle.Phase, s.camera.Zoom)
	}
}

func TestCutsceneErrorIsExposedAndDoesNotUnlockBattle(t *testing.T) {
	s := cutsceneTestScene(t)
	r, err := s.cutsceneRegistry()
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("scripted action failed")
	if err := r.RegisterCall("fail", func(*yaml.Node) (sequence.Operation, error) {
		return nil, failure
	}, func(node *yaml.Node) error { return sequence.Decode(node, &struct{}{}) }); err != nil {
		t.Fatal(err)
	}
	script, err := r.Load(strings.NewReader("id: broken\nsteps:\n  - call: {name: fail}\n  - camera: {zoom: 2}\n"))
	if err != nil {
		t.Fatal(err)
	}
	s.cutscene = script.NewRunner()
	s.updateCutscene(0)
	if !errors.Is(s.Err(), failure) || s.battle.Phase != democomponents.BattlePhaseCutscene || s.camera.Zoom != 1 {
		t.Fatalf("failure was hidden or execution continued: err=%v phase=%q zoom=%v", s.Err(), s.battle.Phase, s.camera.Zoom)
	}
}
