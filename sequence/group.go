package sequence

import (
	"fmt"
	"time"
)

func (step *compiledStep) start(id string) (Operation, error) {
	switch step.name {
	case "sequence":
		return &Runner{id: id, steps: step.children}, nil
	case "parallel":
		branches := make([]Runner, len(step.children))
		for i := range branches {
			branches[i] = Runner{id: id, steps: step.children[i : i+1]}
		}
		return &parallelOperation{branches: branches}, nil
	default:
		return step.factory(cloneNode(step.args))
	}
}

// All branches receive the same frame delta, in YAML order. There is no
// per-frame allocation or goroutine; completed branches are never updated again.
type parallelOperation struct {
	branches []Runner
}

func (op *parallelOperation) Update(dt time.Duration) (bool, error) {
	allDone := true
	for i := range op.branches {
		branch := &op.branches[i]
		if branch.Done() {
			continue
		}
		done, err := branch.Update(dt)
		if err != nil {
			return false, fmt.Errorf("parallel branch %d: %w", i, err)
		}
		allDone = allDone && done
	}
	return allDone, nil
}

func (op *parallelOperation) Cancel() {
	for i := range op.branches {
		op.branches[i].Cancel()
	}
}
