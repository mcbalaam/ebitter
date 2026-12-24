package mainscene

import (
	"math"
	"strings"
	"testing"
	"time"

	democomponents "github.com/mcbalaam/ebitter/cmd/demo/components"
)

func TestGradientCommandPersistsAfterCutsceneAndCanBeHidden(t *testing.T) {
	s := parallelCutscene(t, `id: gradient
steps:
  - ui: {visible: false}
  - gradient: {visible: true, height: 200, opacity: 0.15, travel: 30, periodMS: 2000}
  - wait: {durationMS: 500}
`)
	g := s.gradient
	if g == nil || !g.visible || !s.uiHidden {
		t.Fatal("the command must show the gradient even when battle UI is hidden")
	}
	t.Cleanup(g.pixel.Deallocate)
	advanceParallelCutscene(s, 500*time.Millisecond)
	if s.cutscene != nil || s.Err() != nil || !g.visible || s.battle.Phase != democomponents.BattlePhaseCommandSelect {
		t.Fatal("the gradient command must not block the sequence on its endless pulse")
	}
	s.Queues.ExecuteUpdate(500 * time.Millisecond)
	if math.Abs(g.offsetY()+30) > 1e-10 {
		t.Fatal("the gradient must continue pulsing after the cutscene ends")
	}
	r, err := s.cutsceneRegistry()
	if err != nil {
		t.Fatal(err)
	}
	run := func(source string) {
		t.Helper()
		script, err := r.Load(strings.NewReader(source))
		if err != nil {
			t.Fatal(err)
		}
		s.cutscene = script.NewRunner()
		s.updateCutscene(0)
		if s.cutscene != nil || s.Err() != nil {
			t.Fatalf("instant gradient command failed: %v", s.Err())
		}
	}
	run("id: hide\nsteps:\n  - gradient: {visible: false}\n")
	before := g.offsetY()
	s.Queues.ExecuteUpdate(time.Second)
	if g.visible || g.offsetY() != before {
		t.Fatal("hiding must stop both rendering and animation")
	}
	run("id: show\nsteps:\n  - gradient: {visible: true, periodMS: 2000}\n")
	if !g.visible || g.offsetY() != 0 {
		t.Fatal("showing again must restart the pulse")
	}
	s.Queues.ExecuteUpdate(100 * time.Millisecond)
	if math.Abs(g.offsetY()+.12) > 1e-10 {
		t.Fatal("repeated show commands must not schedule duplicate animation updates")
	}
	s.Queues.Pause()
	s.Queues.ExecuteUpdate(time.Second)
	if math.Abs(g.offsetY()+.12) > 1e-10 {
		t.Fatal("the gradient must respect scene pause")
	}
	s.Queues.Resume()
	s.Queues.ExecuteUpdate(100 * time.Millisecond)
	if math.Abs(g.offsetY()+.96) > 1e-10 {
		t.Fatal("the gradient did not resume its paused phase")
	}
}

func TestGradientStepValidatesBeforeCreatingEffects(t *testing.T) {
	s := cutsceneTestScene(t)
	r, err := s.cutsceneRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []string{
		"{}", "{visible: true, typo: 1}", "{visible: true, height: 0}",
		"{visible: true, height: .nan}", "{visible: true, opacity: -0.1}",
		"{visible: true, opacity: 1.1}", "{visible: true, travel: -1}",
		"{visible: true, travel: .inf}", "{visible: true, periodMS: 0}",
		"{visible: true, periodMS: -1}", "{visible: true, periodMS: 9223372036855}",
	} {
		source := "id: invalid\nsteps:\n  - gradient: {visible: true}\n  - gradient: " + cfg + "\n"
		if _, err := r.Load(strings.NewReader(source)); err == nil {
			t.Errorf("invalid gradient settings accepted: %s", cfg)
		}
		if s.gradient != nil {
			t.Fatal("invalid scripts must not create a visible gradient or allocate its resources")
		}
	}
}
