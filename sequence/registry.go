package sequence

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Operation is work started by a factory. Update reports successful completion;
// Cancel releases any active work. A runner calls Cancel at most once.
type Operation interface {
	Update(time.Duration) (bool, error)
	Cancel()
}

// Factory starts an operation when its step is reached, never during loading.
// Returning nil, nil completes a synchronous action immediately.
type Factory func(*yaml.Node) (Operation, error)

// Validator checks configuration without starting work or producing effects.
type Validator func(*yaml.Node) error

type registration struct {
	factory  Factory
	validate Validator
}

// Registry binds a scene's step adapters and named Go handlers. Registrations
// cannot be replaced. Configure a registry before loading scripts; registration
// and loading are not safe for concurrent use.
type Registry struct {
	steps map[string]registration
	calls map[string]registration
}

// NewRegistry creates a scene-local registry with wait, call, sequence and parallel built in.
func NewRegistry() *Registry {
	return &Registry{
		steps: map[string]registration{
			"wait": {factory: newWait, validate: validateWait},
		},
		calls: make(map[string]registration),
	}
}

// RegisterStep binds a YAML operation such as camera or say. The built-in call,
// sequence, parallel and await names are reserved (await is step metadata).
func (r *Registry) RegisterStep(name string, factory Factory, validator Validator) error {
	if name == "call" || name == "sequence" || name == "parallel" || name == "await" {
		return fmt.Errorf("step %q is already registered", name)
	}
	return register(&r.steps, "step", name, factory, validator)
}

// RegisterCall binds an explicitly named Go handler for the call operation.
func (r *Registry) RegisterCall(name string, factory Factory, validator Validator) error {
	return register(&r.calls, "call", name, factory, validator)
}

func register(entries *map[string]registration, kind, name string, factory Factory, validator Validator) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%s name must not be empty", kind)
	}
	if factory == nil || validator == nil {
		return fmt.Errorf("%s %q requires a factory and validator", kind, name)
	}
	if _, exists := (*entries)[name]; exists {
		return fmt.Errorf("%s %q is already registered", kind, name)
	}
	if *entries == nil {
		*entries = make(map[string]registration)
	}
	(*entries)[name] = registration{factory: factory, validate: validator}
	return nil
}

type compiledStep struct {
	name       string
	factory    Factory
	args       *yaml.Node
	children   []compiledStep
	background bool
}

// Script is an immutable, fully validated sequence. Its bindings are captured
// at load time, and it can create multiple independent runners.
type Script struct {
	id    string
	steps []compiledStep
}

// ID is the scenario's YAML identifier.
func (s *Script) ID() string { return s.id }

// Load parses exactly one YAML document and validates every step before any
// factory can run. Errors identify the script and zero-based step when known.
func (r *Registry) Load(reader io.Reader) (*Script, error) {
	decoder := yaml.NewDecoder(reader)
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("sequence: %w", err)
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, fmt.Errorf("sequence: %w", err)
		}
		return nil, fmt.Errorf("sequence: expected one YAML document")
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("sequence: expected script mapping")
	}
	root := document.Content[0]
	var idNode, stepsNode *yaml.Node
	seen := make(map[string]bool, 2)
	for i := 0; i < len(root.Content); i += 2 {
		key, value := root.Content[i], root.Content[i+1]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" {
			return nil, fmt.Errorf("sequence: expected string script key")
		}
		if seen[key.Value] {
			return nil, fmt.Errorf("sequence: duplicate key %q", key.Value)
		}
		seen[key.Value] = true
		switch key.Value {
		case "id":
			idNode = value
		case "steps":
			stepsNode = value
		default:
			return nil, fmt.Errorf("sequence: unknown key %q", key.Value)
		}
	}
	if idNode == nil || idNode.Kind != yaml.ScalarNode || idNode.Tag != "!!str" || strings.TrimSpace(idNode.Value) == "" {
		return nil, fmt.Errorf("sequence: id must be a nonempty string")
	}
	script := &Script{id: idNode.Value}
	if stepsNode == nil || stepsNode.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("script %q: steps must be a sequence", script.id)
	}
	script.steps = make([]compiledStep, 0, len(stepsNode.Content))
	for index, node := range stepsNode.Content {
		step, err := r.compileStep(node, true)
		if err != nil {
			return nil, stepError(script.id, index, step.name, err)
		}
		script.steps = append(script.steps, step)
	}
	return script, nil
}

// Check the complete YAML tree once before recursively compiling group children.
func (r *Registry) compileStep(node *yaml.Node, checkYAML bool) (compiledStep, error) {
	step := compiledStep{name: "unknown"}
	if node.Kind != yaml.MappingNode || len(node.Content) == 0 || len(node.Content)%2 != 0 {
		return step, fmt.Errorf("expected one operation and optional await metadata per step")
	}
	var args *yaml.Node
	seenAwait := false
	for i := 0; i < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || strings.TrimSpace(key.Value) == "" {
			return step, fmt.Errorf("step keys must be nonempty strings")
		}
		if key.Value == "await" {
			if seenAwait {
				return step, fmt.Errorf("duplicate await metadata")
			}
			seenAwait = true
			if value.Kind != yaml.ScalarNode || value.Tag != "!!bool" {
				return step, fmt.Errorf("await must be a boolean")
			}
			var await bool
			if err := value.Decode(&await); err != nil {
				return step, err
			}
			step.background = !await
			continue
		}
		if args != nil {
			return step, fmt.Errorf("expected exactly one operation per step")
		}
		step.name, args = key.Value, value
	}
	if args == nil {
		return step, fmt.Errorf("step has no operation")
	}
	if checkYAML {
		if err := validateYAML(node, make(map[*yaml.Node]bool)); err != nil {
			return step, err
		}
	}
	if step.name == "sequence" || step.name == "parallel" {
		if args.Kind != yaml.SequenceNode || len(args.Content) == 0 {
			return step, fmt.Errorf("%s requires a nonempty list of steps", step.name)
		}
		step.children = make([]compiledStep, len(args.Content))
		for i, childNode := range args.Content {
			child, err := r.compileStep(childNode, false)
			if err != nil {
				return step, fmt.Errorf("%s child %d (%s): %w", step.name, i, child.name, err)
			}
			step.children[i] = child
		}
		return step, nil
	}
	var binding registration
	if step.name == "call" {
		var config struct {
			Name yaml.Node `yaml:"name"`
			Args yaml.Node `yaml:"args"`
		}
		if err := Decode(args, &config); err != nil {
			return step, err
		}
		if config.Name.Kind != yaml.ScalarNode || config.Name.Tag != "!!str" || strings.TrimSpace(config.Name.Value) == "" {
			return step, fmt.Errorf("call name must be a nonempty string")
		}
		step.name = fmt.Sprintf("call %q", config.Name.Value)
		var exists bool
		binding, exists = r.calls[config.Name.Value]
		if !exists {
			return step, fmt.Errorf("unknown handler %q", config.Name.Value)
		}
		args = nil
		if config.Args.Kind != 0 {
			args = &config.Args
		}
	} else {
		var exists bool
		binding, exists = r.steps[step.name]
		if !exists {
			return step, fmt.Errorf("unknown operation %q", step.name)
		}
	}
	if err := binding.validate(cloneNode(args)); err != nil {
		return step, err
	}
	step.factory = binding.factory
	step.args = args
	return step, nil
}

func stepError(id string, index int, name string, err error) error {
	return fmt.Errorf("script %q step %d (%s): %w", id, index, name, err)
}

type waitConfig struct {
	DurationMS yaml.Node `yaml:"durationMS"`
}

func waitDuration(node *yaml.Node) (time.Duration, error) {
	var config waitConfig
	if err := Decode(node, &config); err != nil {
		return 0, err
	}
	var durationMS int64
	if config.DurationMS.Kind != 0 {
		if config.DurationMS.Kind != yaml.ScalarNode || config.DurationMS.Tag != "!!int" {
			return 0, fmt.Errorf("durationMS must be an integer")
		}
		if err := config.DurationMS.Decode(&durationMS); err != nil {
			return 0, err
		}
	}
	if durationMS < 0 || durationMS > int64((1<<63-1)/time.Millisecond) {
		return 0, fmt.Errorf("durationMS must be nonnegative and fit in time.Duration")
	}
	return time.Duration(durationMS) * time.Millisecond, nil
}

func validateWait(node *yaml.Node) error {
	_, err := waitDuration(node)
	return err
}

func newWait(node *yaml.Node) (Operation, error) {
	duration, err := waitDuration(node)
	if err != nil {
		return nil, err
	}
	if duration == 0 {
		return nil, nil
	}
	return &waitOperation{remaining: duration}, nil
}

type waitOperation struct {
	remaining time.Duration
}

func (w *waitOperation) Update(dt time.Duration) (bool, error) {
	if dt >= w.remaining {
		w.remaining = 0
		return true, nil
	}
	w.remaining -= dt
	return false, nil
}

func (w *waitOperation) Cancel() {}
