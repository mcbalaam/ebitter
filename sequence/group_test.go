package sequence_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mcbalaam/ebitter/sequence"
	"gopkg.in/yaml.v3"
)

type groupAction struct {
	remaining time.Duration
	updates   []time.Duration
	cancels   int
	err       error
}

func (a *groupAction) Update(dt time.Duration) (bool, error) {
	a.updates = append(a.updates, dt)
	a.remaining -= dt
	return a.remaining <= 0, a.err
}

func (a *groupAction) Cancel() { a.cancels++ }

func TestParallelStartsTogetherAndWaitsForAll(t *testing.T) {
	r := sequence.NewRegistry()
	short := &groupAction{remaining: 30 * time.Millisecond}
	long := &groupAction{remaining: 100 * time.Millisecond}
	started, continued := 0, 0
	for name, action := range map[string]*groupAction{"short": short, "long": long} {
		registerCall(t, r, name, func(*yaml.Node) (sequence.Operation, error) {
			started++
			return action, nil
		})
	}
	registerCall(t, r, "next", func(*yaml.Node) (sequence.Operation, error) { continued++; return nil, nil })
	runner := load(t, r, `id: together
steps:
  - parallel:
      - call: {name: short}
      - call: {name: long}
  - call: {name: next}
`).NewRunner()
	update(t, runner, 0, false)
	if started != 2 {
		t.Fatal("both branches must start in the same update")
	}
	update(t, runner, 40*time.Millisecond, false)
	if continued != 0 || short.remaining > 0 || long.remaining != 60*time.Millisecond {
		t.Fatal("parallel time was serialized or the group finished before its longest branch")
	}
	update(t, runner, 60*time.Millisecond, true)
	if continued != 1 || started != 2 || len(short.updates) != 2 || len(long.updates) != 3 {
		t.Fatal("completed branches must not restart or receive further updates")
	}
}

func TestParallelSequenceCanDelayNestedWork(t *testing.T) {
	r := sequence.NewRegistry()
	started, finished := 0, 0
	registerCall(t, r, "start", func(*yaml.Node) (sequence.Operation, error) { started++; return nil, nil })
	registerCall(t, r, "finish", func(*yaml.Node) (sequence.Operation, error) { finished++; return nil, nil })
	runner := load(t, r, `id: delayed
steps:
  - parallel:
      - wait: {durationMS: 100}
      - sequence:
          - wait: {durationMS: 40}
          - parallel:
              - call: {name: start}
              - wait: {durationMS: 60}
          - call: {name: finish}
`).NewRunner()
	update(t, runner, 0, false)
	update(t, runner, 39*time.Millisecond, false)
	if started != 0 {
		t.Fatal("delayed branch started before its wait elapsed")
	}
	update(t, runner, time.Millisecond, false)
	if started != 1 || finished != 0 {
		t.Fatal("nested work must start at the delay boundary without reusing elapsed time")
	}
	update(t, runner, 59*time.Millisecond, false)
	if finished != 0 {
		t.Fatal("the nested wait consumed time twice")
	}
	update(t, runner, time.Millisecond, true)
	if finished != 1 {
		t.Fatal("nested groups did not resume their containing sequence")
	}
}

func TestParallelCancelStopsOnlyUnfinishedWork(t *testing.T) {
	r := sequence.NewRegistry()
	short := &groupAction{remaining: 20 * time.Millisecond}
	long := &groupAction{remaining: time.Second}
	for name, action := range map[string]*groupAction{"short": short, "long": long} {
		registerCall(t, r, name, func(*yaml.Node) (sequence.Operation, error) { return action, nil })
	}
	continued := 0
	registerCall(t, r, "next", func(*yaml.Node) (sequence.Operation, error) { continued++; return nil, nil })
	runner := load(t, r, `id: canceled
steps:
  - parallel:
      - call: {name: short}
      - call: {name: long}
      - sequence:
          - wait: {durationMS: 100}
          - call: {name: next}
  - call: {name: next}
`).NewRunner()
	update(t, runner, 0, false)
	update(t, runner, 20*time.Millisecond, false)
	runner.Cancel()
	runner.Cancel()
	done, err := runner.Update(time.Second)
	if !done || !errors.Is(err, sequence.ErrCanceled) || long.cancels != 1 || short.cancels != 0 || continued != 0 {
		t.Fatalf("cancellation: done=%v err=%v short=%d long=%d continued=%d", done, err, short.cancels, long.cancels, continued)
	}
}

func TestParallelFailureCancelsSiblingsAndPreservesContext(t *testing.T) {
	for _, failAtStart := range []bool{false, true} {
		t.Run(map[bool]string{false: "update", true: "factory"}[failAtStart], func(t *testing.T) {
			r := sequence.NewRegistry()
			failure := errors.New("branch failed")
			first := &groupAction{remaining: time.Second}
			failing := &groupAction{remaining: time.Second}
			last := &groupAction{remaining: time.Second}
			lastStarted := false
			registerCall(t, r, "first", func(*yaml.Node) (sequence.Operation, error) { return first, nil })
			registerCall(t, r, "fail", func(*yaml.Node) (sequence.Operation, error) {
				if failAtStart {
					return nil, failure
				}
				return failing, nil
			})
			registerCall(t, r, "last", func(*yaml.Node) (sequence.Operation, error) { lastStarted = true; return last, nil })
			runner := load(t, r, `id: broken
steps:
  - parallel:
      - call: {name: first}
      - call: {name: fail}
      - call: {name: last}
`).NewRunner()
			if !failAtStart {
				update(t, runner, 0, false)
				failing.err = failure
			}
			done, err := runner.Update(time.Millisecond)
			if !done || !errors.Is(err, failure) || first.cancels != 1 || lastStarted == failAtStart {
				t.Fatalf("failure did not stop siblings: done=%v err=%v first=%d lastStarted=%v", done, err, first.cancels, lastStarted)
			}
			if !failAtStart && (failing.cancels != 1 || last.cancels != 1) {
				t.Fatal("failure must cancel every running sibling once")
			}
			if !strings.Contains(err.Error(), `script "broken" step 0 (parallel)`) || !strings.Contains(err.Error(), "parallel branch 1") {
				t.Fatalf("missing nested failure context: %v", err)
			}
			runner.Cancel()
			if _, again := runner.Update(time.Second); again != err || first.cancels != 1 {
				t.Fatal("terminal failures must not restart cleanup or execution")
			}
		})
	}
}

func TestGroupsValidateAllNestedStepsBeforeEffects(t *testing.T) {
	r := sequence.NewRegistry()
	effects := 0
	registerCall(t, r, "effect", func(*yaml.Node) (sequence.Operation, error) { effects++; return nil, nil })
	for _, group := range []string{
		"parallel: []", "sequence: []", "parallel: {}", "sequence: null",
		"parallel: [{sequence: [{call: {name: missing}}]}]",
		"sequence: [{parallel: [{wait: {durationMS: -1}}]}]",
		"parallel: [{call: {name: effect, args: {unknown: true}}}]",
		"parallel: [{wait: {durationMS: 1, durationMS: 2}}]",
	} {
		source := "id: validation\nsteps:\n  - call: {name: effect}\n  - " + group + "\n"
		if _, err := r.Load(strings.NewReader(source)); err == nil {
			t.Errorf("invalid nested group accepted: %s", group)
		}
		if effects != 0 {
			t.Fatal("validation must finish before any branch produces effects")
		}
	}
}

func TestParallelScriptsHaveIndependentExecutions(t *testing.T) {
	r := sequence.NewRegistry()
	completed := 0
	registerCall(t, r, "done", func(*yaml.Node) (sequence.Operation, error) { completed++; return nil, nil })
	script := load(t, r, `id: reusable
steps:
  - parallel:
      - wait: {durationMS: 100}
      - sequence:
          - wait: {durationMS: 50}
          - call: {name: done}
`)
	a, b := script.NewRunner(), script.NewRunner()
	update(t, a, 0, false)
	update(t, b, 0, false)
	update(t, a, 100*time.Millisecond, true)
	update(t, b, 25*time.Millisecond, false)
	if completed != 1 {
		t.Fatal("one runner changed another runner's parallel state")
	}
	update(t, b, 75*time.Millisecond, true)
	if completed != 2 {
		t.Fatal("a reused script must execute its branches independently")
	}
}
