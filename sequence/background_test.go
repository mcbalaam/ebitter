package sequence_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mcbalaam/ebitter/sequence"
	"gopkg.in/yaml.v3"
)

func TestAwaitFalseContinuesAndUpdatesBackgroundOncePerFrame(t *testing.T) {
	r := sequence.NewRegistry()
	background := &groupAction{remaining: 300 * time.Millisecond}
	foreground := &groupAction{remaining: 200 * time.Millisecond}
	started := 0
	registerCall(t, r, "background", func(*yaml.Node) (sequence.Operation, error) { return background, nil })
	registerCall(t, r, "foreground", func(*yaml.Node) (sequence.Operation, error) { started++; return foreground, nil })
	runner := load(t, r, `id: background
steps:
  - call: {name: background}
    await: false
  - wait: {durationMS: 100}
  - call: {name: foreground}
`).NewRunner()
	update(t, runner, 0, false)
	update(t, runner, 100*time.Millisecond, false)
	if started != 1 || !slices.Equal(foreground.updates, []time.Duration{0}) {
		t.Fatal("background work blocked later steps or reused time at a foreground boundary")
	}
	update(t, runner, 100*time.Millisecond, false)
	update(t, runner, 100*time.Millisecond, true)
	if !slices.Equal(background.updates, []time.Duration{0, 100 * time.Millisecond, 100 * time.Millisecond, 100 * time.Millisecond}) || background.cancels != 0 {
		t.Fatalf("background must receive each full frame once: %v", background.updates)
	}
}

func TestAwaitFalseDrainsAfterMainStepsAndCanCancelThere(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		r := sequence.NewRegistry()
		action := &groupAction{remaining: time.Second}
		continued := 0
		registerCall(t, r, "background", func(*yaml.Node) (sequence.Operation, error) { return action, nil })
		registerCall(t, r, "next", func(*yaml.Node) (sequence.Operation, error) { continued++; return nil, nil })
		runner := load(t, r, `id: draining
steps:
  - call: {name: background}
    await: false
  - call: {name: next}
`).NewRunner()
		update(t, runner, 0, false)
		if continued != 1 || runner.Done() {
			t.Fatal("the main sequence must continue immediately but retain unfinished work")
		}
		if cancel {
			runner.Cancel()
			runner.Cancel()
			if done, err := runner.Update(time.Second); !done || !errors.Is(err, sequence.ErrCanceled) || action.cancels != 1 {
				t.Fatalf("cancel while draining: done=%v err=%v cancels=%d", done, err, action.cancels)
			}
		} else {
			update(t, runner, time.Second, true)
			if action.cancels != 0 {
				t.Fatal("successful background work was canceled")
			}
		}
	}
}

func TestBackgroundFailureUsesOriginalStepAndCancelsOnlyRunningWork(t *testing.T) {
	r := sequence.NewRegistry()
	finished := &groupAction{remaining: time.Millisecond}
	running := &groupAction{remaining: time.Second}
	failing := &groupAction{remaining: time.Second}
	foreground := &groupAction{remaining: time.Second}
	for name, action := range map[string]*groupAction{"finished": finished, "running": running, "failing": failing, "foreground": foreground} {
		registerCall(t, r, name, func(*yaml.Node) (sequence.Operation, error) { return action, nil })
	}
	runner := load(t, r, `id: failure
steps:
  - call: {name: finished}
    await: false
  - call: {name: running}
    await: false
  - call: {name: failing}
    await: false
  - call: {name: foreground}
`).NewRunner()
	update(t, runner, 0, false)
	failure := errors.New("background failed")
	failing.err = failure
	done, err := runner.Update(time.Millisecond)
	if !done || !errors.Is(err, failure) || !strings.Contains(err.Error(), `step 2 (call "failing")`) {
		t.Fatalf("lost original background step: %v", err)
	}
	if finished.cancels != 0 || running.cancels != 1 || failing.cancels != 1 || foreground.cancels != 1 {
		t.Fatal("background failure must cancel unfinished work exactly once, not already completed work")
	}
	runner.Cancel()
	if _, again := runner.Update(time.Second); again != err || running.cancels != 1 {
		t.Fatal("terminal background failure must be stable")
	}
}

func TestAwaitFalseWorksForNestedGroupsAndReusedScripts(t *testing.T) {
	r := sequence.NewRegistry()
	continued := 0
	registerCall(t, r, "next", func(*yaml.Node) (sequence.Operation, error) { continued++; return nil, nil })
	script := load(t, r, `id: nested
steps:
  - sequence:
      - wait: {durationMS: 100}
        await: false
      - call: {name: next}
    await: false
  - call: {name: next}
`)
	a, b := script.NewRunner(), script.NewRunner()
	update(t, a, 0, false)
	if continued != 2 {
		t.Fatal("a nonblocking group must continue both its child sequence and its parent")
	}
	update(t, a, 50*time.Millisecond, false)
	update(t, b, 0, false)
	update(t, b, 100*time.Millisecond, true)
	update(t, a, 50*time.Millisecond, true)
	if continued != 4 {
		t.Fatal("reused scripts must own independent background operations")
	}
}

func TestAwaitMetadataValidationAndExplicitTrue(t *testing.T) {
	r := sequence.NewRegistry()
	effects := 0
	registerCall(t, r, "effect", func(*yaml.Node) (sequence.Operation, error) { effects++; return nil, nil })
	for _, step := range []string{
		"{call: {name: effect}, await: null}",
		"{call: {name: effect}, await: 0}",
		"{call: {name: effect}, await: 'false'}",
		"{call: {name: effect}, await: false, await: true}",
		"{await: false}",
		"{call: {name: effect}, await: false, wait: {durationMS: 1}}",
		"{parallel: [{wait: {durationMS: 1}, await: invalid}]}",
	} {
		if _, err := r.Load(strings.NewReader("id: invalid\nsteps:\n  - call: {name: effect}\n  - " + step + "\n")); err == nil {
			t.Errorf("invalid metadata accepted: %s", step)
		}
		if effects != 0 {
			t.Fatal("metadata validation must finish before effects")
		}
	}
	runner := load(t, r, `id: explicit
steps:
  - await: true
    wait: {durationMS: 100}
  - call: {name: effect}
`).NewRunner()
	update(t, runner, 0, false)
	if effects != 0 {
		t.Fatal("await: true must preserve blocking behavior")
	}
	update(t, runner, 100*time.Millisecond, true)
	if effects != 1 {
		t.Fatal("the step after an explicit await did not run")
	}
}

type cancelingBackground struct {
	cancel  func()
	cancels int
}

func (a *cancelingBackground) Update(dt time.Duration) (bool, error) {
	if dt > 0 {
		a.cancel()
	}
	return false, nil
}
func (a *cancelingBackground) Cancel() { a.cancels++ }

func TestBackgroundCanCancelItsRunnerWhileDraining(t *testing.T) {
	r := sequence.NewRegistry()
	action := &cancelingBackground{}
	registerCall(t, r, "cancel", func(*yaml.Node) (sequence.Operation, error) { return action, nil })
	runner := load(t, r, "id: cancel\nsteps:\n  - call: {name: cancel}\n    await: false\n").NewRunner()
	action.cancel = runner.Cancel
	update(t, runner, 0, false)
	if done, err := runner.Update(time.Millisecond); !done || !errors.Is(err, sequence.ErrCanceled) || action.cancels != 1 {
		t.Fatalf("reentrant background cancellation: done=%v err=%v cancels=%d", done, err, action.cancels)
	}
}
