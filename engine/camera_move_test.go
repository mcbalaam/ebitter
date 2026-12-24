package engine

import (
	"testing"
	"time"

	"github.com/mcbalaam/ebitter/queues"
	"github.com/mcbalaam/ebitter/tween"
)

func TestScriptedCameraMoveCompletesOnItsQueue(t *testing.T) {
	q := &queues.UpdateQueue{}
	c := NewCamera()
	c.SetZoomLimits(1, 4)
	c.SetUpdateQueue(q)
	move, err := c.MoveTo(200, 100, 2, time.Second, tween.Linear)
	if err != nil {
		t.Fatal(err)
	}
	q.Execute(500 * time.Millisecond)
	if move.Done() || c.X != 100 || c.Y != 50 || c.Zoom != 1.5 {
		t.Fatalf("halfway: done=%v view=(%v,%v,%v)", move.Done(), c.X, c.Y, c.Zoom)
	}
	q.Execute(500 * time.Millisecond)
	if !move.Done() || move.Canceled() || c.X != 200 || c.Y != 100 || c.Zoom != 2 {
		t.Fatalf("finished: done=%v canceled=%v view=(%v,%v,%v)", move.Done(), move.Canceled(), c.X, c.Y, c.Zoom)
	}
}

func TestCameraMoveInterruptionDoesNotLeaveCompetingTweens(t *testing.T) {
	q := &queues.UpdateQueue{}
	c := NewCamera()
	c.SetUpdateQueue(q)
	first, _ := c.MoveTo(100, 100, 1, time.Second, tween.Linear)
	q.Execute(500 * time.Millisecond)
	second, _ := c.MoveTo(200, 200, 1, time.Second, tween.Linear)
	first.Cancel()
	if !first.Done() || !first.Canceled() {
		t.Fatal("replacement must interrupt the first move")
	}
	q.Execute(time.Second)
	if !second.Done() || second.Canceled() || c.X != 200 || c.Y != 200 {
		t.Fatal("canceling the old move must not stop its replacement")
	}
	third, _ := c.MoveTo(300, 300, 1, time.Second, tween.Linear)
	c.CenterOn(400, 400)
	q.Execute(time.Second)
	if !third.Canceled() || c.X != 400 || c.Y != 400 {
		t.Fatal("normal camera control must interrupt a scripted move")
	}
}

func TestCancelCameraMoveFreezesView(t *testing.T) {
	q := &queues.UpdateQueue{}
	c := NewCamera()
	c.SetUpdateQueue(q)
	move, _ := c.MoveTo(100, 100, 1, time.Second, tween.Linear)
	q.Execute(500 * time.Millisecond)
	move.Cancel()
	q.Execute(time.Second)
	if c.X != 50 || c.Y != 50 || !move.Canceled() {
		t.Fatalf("canceled camera moved: (%v,%v)", c.X, c.Y)
	}
}
