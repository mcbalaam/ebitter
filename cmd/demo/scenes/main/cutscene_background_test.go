package mainscene

import (
	"errors"
	"math"
	"testing"
	"time"

	democomponents "github.com/mcbalaam/ebitter/cmd/demo/components"
	"github.com/mcbalaam/ebitter/sequence"
)

func TestNonblockingCameraStartsDialogueWithoutParallelGroup(t *testing.T) {
	s := parallelCutscene(t, `id: background-camera
steps:
  - ui: {visible: false}
  - camera: {zoom: 2, durationMS: 2000, easing: linear}
    await: false
  - say:
      speaker: trainingDummy
      lines: ["$sA$p600$e"]
`)
	if !s.Dialog.Active() || !s.uiHidden {
		t.Fatal("await: false must start dialogue without waiting for the camera")
	}
	advanceParallelCutscene(s, 200*time.Millisecond)
	if !s.Dialog.Active() || math.Abs(s.camera.Zoom-1.1) > 1e-10 {
		t.Fatal("camera and dialogue must advance together without a parallel group")
	}
	advanceParallelCutscene(s, 500*time.Millisecond)
	if s.Dialog.Active() || s.cutscene == nil || !s.uiHidden || s.battle.Phase != democomponents.BattlePhaseCutscene {
		t.Fatal("the cutscene must retain ownership of its unfinished background camera")
	}
	advanceParallelCutscene(s, 1300*time.Millisecond)
	if s.Err() != nil || s.cutscene != nil || s.uiHidden || s.camera.Zoom != 2 || s.battle.Phase != democomponents.BattlePhaseCommandSelect {
		t.Fatalf("background camera did not finish cleanly: %v", s.Err())
	}
}

func TestNonblockingDialogueKeepsTypingDuringWaitAndDelayedZoom(t *testing.T) {
	s := parallelCutscene(t, `id: background-dialogue
steps:
  - say:
      speaker: trainingDummy
      lines: ["$sA$p800$e"]
    await: false
  - wait: {durationMS: 200}
  - camera: {zoom: 2, durationMS: 200, easing: linear}
    await: false
`)
	advanceParallelCutscene(s, 100*time.Millisecond)
	if !s.Dialog.Active() || s.camera.Zoom != 1 {
		t.Fatal("dialogue must run while the foreground waits")
	}
	advanceParallelCutscene(s, 100*time.Millisecond)
	advanceParallelCutscene(s, 200*time.Millisecond)
	if s.camera.Zoom != 2 || !s.Dialog.Active() || s.cutscene == nil {
		t.Fatal("a completed background zoom must not abandon unfinished background dialogue")
	}
	advanceParallelCutscene(s, 500*time.Millisecond)
	if s.cutscene != nil || s.Dialog.Active() || s.Err() != nil {
		t.Fatalf("background dialogue was not updated once per frame: %v", s.Err())
	}
}

func TestNonblockingCutsceneCancellationStopsEveryOwnedAction(t *testing.T) {
	s := parallelCutscene(t, `id: background-cancel
steps:
  - ui: {visible: false}
  - say:
      speaker: trainingDummy
      lines: ["$sA$p2000$e"]
    await: false
  - camera: {zoom: 2, durationMS: 400, easing: linear}
    await: false
`)
	advanceParallelCutscene(s, 100*time.Millisecond)
	zoom := s.camera.Zoom
	s.cutscene.Cancel()
	s.updateCutscene(0)
	s.Queues.ExecuteUpdate(time.Second)
	if !errors.Is(s.Err(), sequence.ErrCanceled) || s.Dialog.Active() || s.cutsceneSpeaking || s.uiHidden || s.camera.Zoom != zoom {
		t.Fatal("canceling while draining must stop every action and restore the UI")
	}
}
