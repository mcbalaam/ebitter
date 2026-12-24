package sequence_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mcbalaam/ebitter/sequence"
	"gopkg.in/yaml.v3"
)

type actionConfig struct {
	State string `yaml:"state"`
}

func validateAction(node *yaml.Node) error {
	var config actionConfig
	return sequence.Decode(node, &config)
}

func registerCall(t *testing.T, registry *sequence.Registry, name string, factory sequence.Factory) {
	t.Helper()
	if err := registry.RegisterCall(name, factory, validateAction); err != nil {
		t.Fatal(err)
	}
}

func load(t *testing.T, registry *sequence.Registry, source string) *sequence.Script {
	t.Helper()
	script, err := registry.Load(strings.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}
	return script
}

func update(t *testing.T, runner *sequence.Runner, dt time.Duration, wantDone bool) {
	t.Helper()
	done, err := runner.Update(dt)
	if err != nil || done != wantDone || runner.Done() != wantDone {
		t.Fatalf("Update(%s) = (%v, %v), Done() = %v; want done %v", dt, done, err, runner.Done(), wantDone)
	}
}

func TestSynchronousActionsRunInOrderExactlyOnce(t *testing.T) {
	registry := sequence.NewRegistry()
	var states []string
	registerCall(t, registry, "dummy.reaction", func(node *yaml.Node) (sequence.Operation, error) {
		var config actionConfig
		if err := sequence.Decode(node, &config); err != nil {
			return nil, err
		}
		states = append(states, config.State)
		return nil, nil
	})
	script := load(t, registry, `id: ordering
steps:
  - call: {name: dummy.reaction, args: {state: first}}
  - call: {name: dummy.reaction, args: {state: second}}
  - call: {name: dummy.reaction}
`)
	runner := script.NewRunner()
	if script.ID() != "ordering" || len(states) != 0 {
		t.Fatalf("loading or creating runner executed actions: %v", states)
	}
	update(t, runner, time.Second, true)
	update(t, runner, time.Second, true)
	if !reflect.DeepEqual(states, []string{"first", "second", ""}) {
		t.Fatalf("actions = %v", states)
	}
}

func TestLoadValidatesAllStepsBeforeEffects(t *testing.T) {
	cases := []struct {
		name    string
		badStep string
	}{
		{"unknown handler", "call: {name: missing}"},
		{"unknown operation", "missing: {}"},
		{"unknown args", "call: {name: dummy.reaction, args: {unknown: true}}"},
		{"duplicate args", "call: {name: dummy.reaction, args: {state: idle, state: active}}"},
		{"unknown call key", "call: {name: dummy.reaction, unexpected: 1}"},
		{"duplicate call key", "call: {name: dummy.reaction, name: missing}"},
		{"missing call name", "call: {args: {state: idle}}"},
		{"nonstring call name", "call: {name: 123}"},
		{"multiple operations", "{wait: {durationMS: 1}, call: {name: dummy.reaction}}"},
		{"unknown wait key", "wait: {durationMS: 1, extra: 1}"},
		{"duplicate wait key", "wait: {durationMS: 1, durationMS: 2}"},
		{"negative wait", "wait: {durationMS: -1}"},
		{"negative fractional wait", "wait: {durationMS: -0.5}"},
		{"fractional wait", "wait: {durationMS: 1.5}"},
		{"overflow wait", "wait: {durationMS: 9223372036855}"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			registry := sequence.NewRegistry()
			effects := 0
			registerCall(t, registry, "dummy.reaction", func(*yaml.Node) (sequence.Operation, error) {
				effects++
				return nil, nil
			})
			source := "id: validation\nsteps:\n  - call: {name: dummy.reaction}\n  - " + test.badStep + "\n"
			script, err := registry.Load(strings.NewReader(source))
			if err == nil || script != nil {
				t.Fatalf("invalid script accepted: %v, %v", script, err)
			}
			if effects != 0 {
				t.Fatalf("load produced %d effects", effects)
			}
			if !strings.Contains(err.Error(), `script "validation" step 1`) {
				t.Fatalf("error lacks script/step context: %v", err)
			}
		})
	}
}

func TestLoadRejectsMalformedDocuments(t *testing.T) {
	for _, source := range []string{
		"",
		"[]",
		"id: ''\nsteps: []",
		"id: 123\nsteps: []",
		"id: x",
		"id: x\nsteps: {}",
		"id: x\nsteps: []\nunknown: true",
		"id: x\nid: y\nsteps: []",
		"id: x\nsteps: []\nsteps: []",
		"id: x\nsteps: []\n---\nid: y\nsteps: []",
	} {
		if _, err := sequence.NewRegistry().Load(strings.NewReader(source)); err == nil {
			t.Errorf("accepted malformed document %q", source)
		}
	}
}

func TestWaitsDoNotReuseElapsedTime(t *testing.T) {
	registry := sequence.NewRegistry()
	var states []string
	registerCall(t, registry, "record", func(node *yaml.Node) (sequence.Operation, error) {
		var config actionConfig
		if err := sequence.Decode(node, &config); err != nil {
			return nil, err
		}
		states = append(states, config.State)
		return nil, nil
	})
	runner := load(t, registry, `id: waits
steps:
  - wait: {durationMS: 0}
  - call: {name: record, args: {state: before}}
  - wait: {durationMS: 100}
  - call: {name: record, args: {state: between}}
  - wait: {durationMS: 200}
  - call: {name: record, args: {state: after}}
`).NewRunner()
	update(t, runner, 50*time.Millisecond, false)
	if !reflect.DeepEqual(states, []string{"before"}) {
		t.Fatalf("before first wait finishes: %v", states)
	}
	update(t, runner, time.Second, false)
	if !reflect.DeepEqual(states, []string{"before", "between"}) {
		t.Fatalf("second wait reused elapsed time: %v", states)
	}
	update(t, runner, 199*time.Millisecond, false)
	update(t, runner, time.Millisecond, true)
	if !reflect.DeepEqual(states, []string{"before", "between", "after"}) {
		t.Fatalf("final actions = %v", states)
	}
}

type observedOperation struct {
	updates  []time.Duration
	cancels  int
	err      error
	complete bool
}

func (o *observedOperation) Update(dt time.Duration) (bool, error) {
	o.updates = append(o.updates, dt)
	return o.complete, o.err
}

func (o *observedOperation) Cancel() { o.cancels++ }

func TestAsyncOperationStartsOnceAndGetsZeroAtBoundary(t *testing.T) {
	registry := sequence.NewRegistry()
	first := &observedOperation{}
	second := &observedOperation{}
	started := 0
	if err := registry.RegisterStep("action", func(*yaml.Node) (sequence.Operation, error) {
		started++
		if started == 1 {
			return first, nil
		}
		return second, nil
	}, validateAction); err != nil {
		t.Fatal(err)
	}
	runner := load(t, registry, "id: async\nsteps:\n  - action: {}\n  - action: {}\n").NewRunner()
	update(t, runner, 2*time.Second, false)
	update(t, runner, time.Second, false)
	if started != 1 {
		t.Fatalf("first factory ran %d times", started)
	}
	first.complete = true
	update(t, runner, 3*time.Second, false)
	if started != 2 || !reflect.DeepEqual(second.updates, []time.Duration{0}) {
		t.Fatalf("boundary: started=%d, second updates=%v", started, second.updates)
	}
	second.complete = true
	update(t, runner, time.Second, true)
	if first.cancels != 0 || second.cancels != 0 {
		t.Fatal("successful operations were canceled")
	}
}

func TestCancellationAndFailuresPreventContinuation(t *testing.T) {
	failure := errors.New("action failed")
	for _, mode := range []string{"cancel before start", "cancel active", "factory failure", "operation failure", "negative dt"} {
		t.Run(mode, func(t *testing.T) {
			registry := sequence.NewRegistry()
			operation := &observedOperation{}
			started, continued := 0, 0
			registerCall(t, registry, "first", func(*yaml.Node) (sequence.Operation, error) {
				started++
				if mode == "factory failure" {
					return operation, failure
				}
				return operation, nil
			})
			registerCall(t, registry, "next", func(*yaml.Node) (sequence.Operation, error) {
				continued++
				return nil, nil
			})
			runner := load(t, registry, "id: failure\nsteps:\n  - call: {name: first}\n  - call: {name: next}\n").NewRunner()
			if mode == "cancel before start" {
				runner.Cancel()
			} else if mode != "factory failure" {
				update(t, runner, 0, false)
			}
			if mode == "cancel active" {
				runner.Cancel()
			}
			if mode == "operation failure" {
				operation.err = failure
			}
			dt := time.Duration(0)
			if mode == "negative dt" {
				dt = -1
			}
			done, err := runner.Update(dt)
			if !done || !runner.Done() || err == nil || continued != 0 {
				t.Fatalf("termination = (%v, %v), continued=%d", done, err, continued)
			}
			if strings.HasPrefix(mode, "cancel") && !errors.Is(err, sequence.ErrCanceled) {
				t.Fatalf("cancellation lost sentinel: %v", err)
			}
			if strings.Contains(mode, "failure") && !errors.Is(err, failure) {
				t.Fatalf("failure lost cause: %v", err)
			}
			if !strings.Contains(err.Error(), `script "failure" step 0 (call "first")`) {
				t.Fatalf("missing action context: %v", err)
			}
			runner.Cancel()
			doneAgain, errAgain := runner.Update(time.Second)
			if !doneAgain || errAgain != err || operation.cancels != started || started > 1 || continued != 0 {
				t.Fatalf("terminal state changed: (%v, %v), started=%d, cancels=%d, continued=%d", doneAgain, errAgain, started, operation.cancels, continued)
			}
		})
	}
}

func TestScriptsAreIndependentlyReusableAndOwnTheirConfiguration(t *testing.T) {
	registry := sequence.NewRegistry()
	var received []string
	var retainedValidation *yaml.Node
	if err := registry.RegisterCall("mutating", func(node *yaml.Node) (sequence.Operation, error) {
		received = append(received, node.Content[1].Value)
		node.Content[1].Value = "factory mutation"
		return nil, nil
	}, func(node *yaml.Node) error {
		retainedValidation = node
		return validateAction(node)
	}); err != nil {
		t.Fatal(err)
	}
	script := load(t, registry, `id: reusable
steps:
  - wait: {durationMS: 10}
  - call: {name: mutating, args: {state: original}}
`)
	retainedValidation.Content[1].Value = "validator mutation"
	// Registry growth must not change the captured bindings.
	registerCall(t, registry, "later", func(*yaml.Node) (sequence.Operation, error) { return nil, nil })
	first, second := script.NewRunner(), script.NewRunner()
	update(t, first, 5*time.Millisecond, false)
	update(t, second, 10*time.Millisecond, true)
	if first.Done() {
		t.Fatal("second runner completed first runner")
	}
	update(t, first, 5*time.Millisecond, true)
	update(t, script.NewRunner(), 10*time.Millisecond, true)
	if !reflect.DeepEqual(received, []string{"original", "original", "original"}) {
		t.Fatalf("compiled args were changed: %v", received)
	}
}

func TestRegistrationsAreStrictAndSceneLocal(t *testing.T) {
	factory := func(*yaml.Node) (sequence.Operation, error) { return nil, nil }
	registry := sequence.NewRegistry()
	for _, register := range []func(string, sequence.Factory, sequence.Validator) error{registry.RegisterStep, registry.RegisterCall} {
		for _, name := range []string{"", "   "} {
			if err := register(name, factory, validateAction); err == nil {
				t.Errorf("accepted empty name %q", name)
			}
		}
		if err := register("nil factory", nil, validateAction); err == nil {
			t.Error("accepted nil factory")
		}
		if err := register("nil validator", factory, nil); err == nil {
			t.Error("accepted nil validator")
		}
		if err := register("custom", factory, validateAction); err != nil {
			t.Fatal(err)
		}
		if err := register("custom", factory, validateAction); err == nil {
			t.Error("accepted duplicate registration")
		}
	}
	for _, name := range []string{"wait", "call"} {
		if err := registry.RegisterStep(name, factory, validateAction); err == nil {
			t.Errorf("replaced builtin %q", name)
		}
	}
	if _, err := sequence.NewRegistry().Load(strings.NewReader("id: local\nsteps:\n  - call: {name: custom}")); err == nil {
		t.Error("registrations leaked across registries")
	}
}

func TestDecodeIsStrictAndNilMeansEmptyMapping(t *testing.T) {
	var config actionConfig
	if err := sequence.Decode(nil, &config); err != nil || config.State != "" {
		t.Fatalf("Decode(nil) = (%+v, %v)", config, err)
	}
	for _, source := range []string{
		"unknown: true",
		"state: idle\nstate: active",
		"nested: {state: idle, state: active}",
		"nested: {unknown: true}",
		"[idle]",
	} {
		var document yaml.Node
		if err := yaml.Unmarshal([]byte(source), &document); err != nil {
			t.Fatal(err)
		}
		var nested struct {
			State  string       `yaml:"state"`
			Nested actionConfig `yaml:"nested"`
		}
		if err := sequence.Decode(document.Content[0], &nested); err == nil {
			t.Errorf("accepted invalid config %q", source)
		}
	}
}

func TestEmptyAndZeroWaitScriptsComplete(t *testing.T) {
	for _, source := range []string{
		"id: empty\nsteps: []",
		"id: zero\nsteps:\n  - wait: {durationMS: 0}",
	} {
		runner := load(t, sequence.NewRegistry(), source).NewRunner()
		update(t, runner, 0, true)
		runner.Cancel()
		update(t, runner, time.Second, true)
	}
}
