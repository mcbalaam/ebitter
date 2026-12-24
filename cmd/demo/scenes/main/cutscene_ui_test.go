package mainscene

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/mcbalaam/ebitter/assetfs"
	democomponents "github.com/mcbalaam/ebitter/cmd/demo/components"
	"github.com/mcbalaam/ebitter/queues"
	"github.com/mcbalaam/ebitter/sequence"
)

func startUIScript(t *testing.T, s *demoScene, steps string) {
	t.Helper()
	assetfs.SetFS(fstest.MapFS{
		"prototypes/cutscenes/visibility.yml": &fstest.MapFile{Data: []byte("id: visibility\nsteps:\n" + steps)},
	})
	if err := s.startCutscene("visibility", democomponents.BattlePhaseCommandSelect); err != nil {
		t.Fatal(err)
	}
	s.updateCutscene(0)
}

func TestCutsceneUIRestoresPreviousVisibility(t *testing.T) {
	for _, initiallyHidden := range []bool{false, true} {
		for _, end := range []string{"complete", "cancel", "error"} {
			t.Run(fmt.Sprintf("hidden=%v/%s", initiallyHidden, end), func(t *testing.T) {
				s := cutsceneTestScene(t)
				s.uiHidden = initiallyHidden
				steps := fmt.Sprintf("  - ui: {visible: %t}\n  - wait: {durationMS: 100}\n", initiallyHidden)
				if end == "error" {
					// The real handler fails because this scene has no sound player.
					steps += "  - call: {name: sound.play, args: {name: snd_squeak}}\n"
				}
				startUIScript(t, s, steps)
				if s.uiHidden != !initiallyHidden {
					t.Fatal("UI command did not change visibility during the cutscene")
				}
				if end == "cancel" {
					s.cutscene.Cancel()
				}
				s.updateCutscene(time.Second)
				if s.uiHidden != initiallyHidden || s.cutscene != nil {
					t.Fatal("cutscene exit did not restore its previous UI visibility")
				}
				switch end {
				case "complete":
					if s.Err() != nil || s.battle.Phase != democomponents.BattlePhaseCommandSelect {
						t.Fatalf("successful cutscene did not resume battle: %v", s.Err())
					}
				case "cancel":
					if !errors.Is(s.Err(), sequence.ErrCanceled) {
						t.Fatalf("lost cancellation: %v", s.Err())
					}
				case "error":
					if s.Err() == nil {
						t.Fatal("handler failure was hidden")
					}
				}
			})
		}
	}
}

func TestCutsceneUICanBeShownBeforeCompletion(t *testing.T) {
	s := cutsceneTestScene(t)
	startUIScript(t, s, "  - ui: {visible: false}\n  - wait: {durationMS: 100}\n  - ui: {visible: true}\n  - wait: {durationMS: 100}\n")
	if !s.uiHidden {
		t.Fatal("first UI command must hide the interface")
	}
	s.updateCutscene(100 * time.Millisecond)
	if s.uiHidden || s.cutscene == nil {
		t.Fatal("visible: true must show the UI while the cutscene is still running")
	}
	s.updateCutscene(100 * time.Millisecond)
}

func TestCutsceneUIRejectsInvalidConfigurationBeforeHiding(t *testing.T) {
	s := cutsceneTestScene(t)
	r, err := s.cutsceneRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, config := range []string{"{}", "{visible: null}", "{visible: 123}", "{visible: false, typo: true}"} {
		source := "id: invalid\nsteps:\n  - ui: {visible: false}\n  - ui: " + config + "\n"
		if _, err := r.Load(strings.NewReader(source)); err == nil {
			t.Errorf("invalid UI configuration accepted: %s", config)
		}
		if s.uiHidden {
			t.Fatal("loading an invalid script must not hide the UI")
		}
	}
}

type uiDrawRecorder struct {
	name  string
	drawn *[]string
}

func (r uiDrawRecorder) Draw(*ebiten.Image) { *r.drawn = append(*r.drawn, r.name) }

func TestCutsceneUIHidesBattleLayersButKeepsEnemiesAndDialogue(t *testing.T) {
	s := cutsceneTestScene(t)
	var drawn []string
	for _, entry := range []struct {
		name  string
		layer int
	}{
		{"arena", queues.LayerArena}, {"enemy", queues.LayerEntity},
		{"button", queues.LayerUI}, {"dialogue", queues.LayerText},
	} {
		s.Queues.Draw.ScheduleAt(uiDrawRecorder{entry.name, &drawn}, entry.layer)
	}
	screen := ebiten.NewImage(16, 16)
	t.Cleanup(screen.Deallocate)
	s.uiHidden = true
	s.Draw(screen)
	if !slices.Equal(drawn, []string{"enemy", "dialogue"}) {
		t.Fatalf("hidden UI draws = %v, want enemies and dialogue only", drawn)
	}
	drawn = nil
	s.Pause()
	s.Draw(screen)
	if len(drawn) != 0 {
		t.Fatalf("hidden UI bypassed scene pause: %v", drawn)
	}
	s.Resume()
	s.uiHidden = false
	s.Draw(screen)
	if !slices.Equal(drawn, []string{"arena", "enemy", "button", "dialogue"}) {
		t.Fatalf("showing UI lost scheduled draws or layer order: %v", drawn)
	}
}
