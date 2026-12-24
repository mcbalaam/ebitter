package sequence

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// ErrCanceled distinguishes cancellation from successful completion.
var ErrCanceled = errors.New("sequence canceled")

// Runner owns one execution of a Script. Its methods are intended to be driven
// sequentially by the scene's update loop, not concurrently.
type Runner struct {
	id          string
	steps       []compiledStep
	index       int
	active      Operation
	backgrounds []backgroundOperation
	done        bool
	err         error
}

// NewRunner creates an independent execution without invoking any factories.
func (s *Script) NewRunner() *Runner {
	return &Runner{id: s.id, steps: s.steps, done: len(s.steps) == 0}
}

// Update advances operations in order. Steps with await:false continue in the
// background while later steps run. A sequence finishes only when both its
// steps and background operations finish. After a blocking operation completes,
// successors receive zero dt this frame; existing background work still receives
// the full frame delta. Negative dt terminates execution with an error.
//
// Done is true on success, cancellation, or failure. A terminal error is
// returned unchanged on every subsequent Update.
func (r *Runner) Update(dt time.Duration) (done bool, err error) {
	if r.Done() {
		return true, r.err
	}
	if dt < 0 {
		r.fail(fmt.Errorf("dt must not be negative"))
		return true, r.err
	}
	if err := r.updateBackgrounds(dt); err != nil {
		return true, err
	}
	for r.index < len(r.steps) {
		step := &r.steps[r.index]
		if r.active == nil {
			operation, err := step.start(r.id)
			// A synchronous callback may cancel its own runner.
			if r.done {
				if operation != nil {
					operation.Cancel()
				}
				return true, r.err
			}
			r.active = operation
			if err != nil {
				r.fail(err)
				return true, r.err
			}
			if operation == nil {
				r.index++
				continue
			}
		}
		complete, err := r.active.Update(dt)
		if r.done {
			return true, r.err
		}
		if err != nil {
			r.fail(err)
			return true, r.err
		}
		if step.background {
			if !complete {
				r.trackBackground(r.index, r.active)
			}
			r.active = nil
			r.index++
			continue
		}
		if !complete {
			return false, nil
		}
		r.active = nil
		r.index++
		dt = 0
	}
	if len(r.backgrounds) != 0 {
		return false, nil
	}
	r.done = true
	return true, nil
}

// Cancel stops both foreground and background operations once and prevents
// every remaining factory from running. Repeated cancellation and cancellation
// after successful completion or failure have no effect.
func (r *Runner) Cancel() {
	if r.Done() {
		return
	}
	r.fail(ErrCanceled)
}

// Done reports whether execution terminated, including cancellation or failure.
// A zero-value Runner is already done.
func (r *Runner) Done() bool {
	return r.done || r.steps == nil
}

func (r *Runner) fail(err error) {
	index := r.index
	if index == len(r.steps) {
		index = r.backgrounds[0].index
	}
	r.failAt(index, err)
}

func (r *Runner) failAt(index int, err error) {
	r.err = stepError(r.id, index, r.steps[index].name, err)
	r.done = true
	operation, backgrounds := r.active, r.backgrounds
	r.active, r.backgrounds = nil, nil
	if operation != nil {
		operation.Cancel()
	}
	for _, background := range backgrounds {
		if background.operation != nil {
			background.operation.Cancel()
		}
	}
}

type backgroundOperation struct {
	index     int
	operation Operation
}

func (r *Runner) trackBackground(index int, operation Operation) {
	if r.backgrounds == nil {
		// Each step starts at most once; reserve enough space once, only for
		// runners that actually launch asynchronous background work.
		capacity := 0
		for _, step := range r.steps {
			if step.background {
				capacity++
			}
		}
		r.backgrounds = make([]backgroundOperation, 0, capacity)
	}
	r.backgrounds = append(r.backgrounds, backgroundOperation{index, operation})
}

func (r *Runner) updateBackgrounds(dt time.Duration) error {
	for i := range r.backgrounds {
		background := r.backgrounds[i]
		complete, err := background.operation.Update(dt)
		if r.done {
			return r.err
		}
		if err != nil {
			r.failAt(background.index, err)
			return r.err
		}
		if complete {
			r.backgrounds[i].operation = nil
		}
	}
	r.backgrounds = slices.DeleteFunc(r.backgrounds, func(background backgroundOperation) bool {
		return background.operation == nil
	})
	return nil
}
