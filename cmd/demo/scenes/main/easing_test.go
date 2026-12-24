package mainscene

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestCameraStepUsesCSSBezierTime(t *testing.T) {
	s := cutsceneTestScene(t)
	r, err := s.cutsceneRegistry()
	if err != nil {
		t.Fatal(err)
	}
	script, err := r.Load(strings.NewReader(`id: bezier
steps:
  - camera:
      zoom: 2
      durationMS: 1600
      easing: cubic-bezier(0, .8, .5, 1)
`))
	if err != nil {
		t.Fatal(err)
	}
	runner := script.NewRunner()
	if _, err := runner.Update(0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runner.Cancel)
	s.Queues.ExecuteUpdate(500 * time.Millisecond)
	if math.Abs(s.camera.Zoom-1.8) > 1e-10 {
		t.Fatalf("zoom at 31.25%% time = %v, want 1.8", s.camera.Zoom)
	}
	s.Queues.ExecuteUpdate(1100 * time.Millisecond)
	if done, err := runner.Update(0); err != nil || !done || s.camera.Zoom != 2 {
		t.Fatalf("final zoom=%v, done=%v, err=%v", s.camera.Zoom, done, err)
	}
}

func TestCameraStepRejectsMalformedBezier(t *testing.T) {
	s := cutsceneTestScene(t)
	r, err := s.cutsceneRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, easing := range []string{
		"cubic-bezier(0,.8,.5)", "cubic-bezier(0,no,.5,1)",
		"cubic-bezier(-.1,.8,.5,1)", "cubic-bezier(0,NaN,.5,1)",
	} {
		source := "id: invalid\nsteps:\n  - camera:\n      zoom: 2\n      easing: " + easing + "\n"
		if _, err := r.Load(strings.NewReader(source)); err == nil {
			t.Errorf("invalid easing accepted: %s", easing)
		}
	}
}
