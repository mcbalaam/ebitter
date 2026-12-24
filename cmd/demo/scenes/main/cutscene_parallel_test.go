package mainscene

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	democomponents "github.com/mcbalaam/ebitter/cmd/demo/components"
	"github.com/mcbalaam/ebitter/sequence"
)

func parallelCutscene(t *testing.T, source string) *demoScene {
	t.Helper()
	s := cutsceneTestScene(t)
	r, err := s.cutsceneRegistry()
	if err != nil {
		t.Fatal(err)
	}
	script, err := r.Load(strings.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}
	s.cutscene = script.NewRunner()
	t.Cleanup(func() {
		if s.cutscene != nil {
			s.cutscene.Cancel()
		}
	})
	s.updateCutscene(0)
	return s
}

func advanceParallelCutscene(s *demoScene, dt time.Duration) {
	s.Queues.ExecuteUpdate(dt)
	s.updateCutscene(dt)
}

func TestParallelCutsceneZoomsWhileEnemySpeaks(t *testing.T) {
	s := parallelCutscene(t, `id: together
steps:
  - ui: {visible: false}
  - parallel:
      - say:
          speaker: trainingDummy
          lines: ["$sA$p600$e"]
      - camera: {zoom: 2, durationMS: 2000, easing: linear}
`)
	if !s.Dialog.Active() || !s.uiHidden {
		t.Fatal("dialogue and hidden UI must begin with the parallel group")
	}
	advanceParallelCutscene(s, 200*time.Millisecond)
	if !s.Dialog.Active() || math.Abs(s.camera.Zoom-1.1) > 1e-10 {
		t.Fatalf("zoom must advance during dialogue: zoom=%v dialogue=%v", s.camera.Zoom, s.Dialog.Active())
	}
	advanceParallelCutscene(s, 500*time.Millisecond)
	if s.Dialog.Active() || s.cutscene == nil || s.battle.Phase != democomponents.BattlePhaseCutscene || !s.uiHidden {
		t.Fatal("finished dialogue must not end the group or show UI while the camera is moving")
	}
	advanceParallelCutscene(s, 1300*time.Millisecond)
	if s.Err() != nil || s.cutscene != nil || s.uiHidden || s.camera.Zoom != 2 || s.battle.Phase != democomponents.BattlePhaseCommandSelect {
		t.Fatalf("both branches must finish before control returns: err=%v phase=%s zoom=%v", s.Err(), s.battle.Phase, s.camera.Zoom)
	}
}

func TestParallelCutsceneCanDelayZoomDuringDialogue(t *testing.T) {
	s := parallelCutscene(t, `id: delayed
steps:
  - parallel:
      - say:
          speaker: trainingDummy
          lines: ["$sA$p800$e"]
      - sequence:
          - wait: {durationMS: 200}
          - camera: {zoom: 2, durationMS: 400, easing: linear}
`)
	advanceParallelCutscene(s, 100*time.Millisecond)
	if s.camera.Zoom != 1 || !s.Dialog.Active() {
		t.Fatal("dialogue must start before the delayed camera")
	}
	advanceParallelCutscene(s, 100*time.Millisecond)
	advanceParallelCutscene(s, 200*time.Millisecond)
	if s.camera.Zoom != 1.5 || !s.Dialog.Active() {
		t.Fatal("delayed camera must move while the existing dialogue continues")
	}
	advanceParallelCutscene(s, 200*time.Millisecond)
	if s.camera.Zoom != 2 || s.cutscene == nil || !s.Dialog.Active() {
		t.Fatal("completed zoom must wait for the remaining dialogue")
	}
	advanceParallelCutscene(s, 300*time.Millisecond)
	if s.cutscene != nil || s.Err() != nil {
		t.Fatalf("delayed group did not complete: %v", s.Err())
	}
}

func TestParallelCutsceneCancellationStopsCameraAndDialogue(t *testing.T) {
	s := parallelCutscene(t, `id: cancel
steps:
  - ui: {visible: false}
  - parallel:
      - say:
          speaker: trainingDummy
          lines: ["$sA$p2000$e"]
      - camera: {zoom: 2, durationMS: 400, easing: linear}
`)
	advanceParallelCutscene(s, 100*time.Millisecond)
	zoom := s.camera.Zoom
	s.cutscene.Cancel()
	s.updateCutscene(0)
	s.Queues.ExecuteUpdate(time.Second)
	if !errors.Is(s.Err(), sequence.ErrCanceled) || s.Dialog.Active() || s.cutsceneSpeaking || s.uiHidden || s.camera.Zoom != zoom {
		t.Fatal("canceling the group must stop dialogue, freeze the camera and restore UI")
	}
}
