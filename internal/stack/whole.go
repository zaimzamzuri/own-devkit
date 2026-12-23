package stack

// Some work can't be left halfway: a database that's emptied and filled
// again, files put back over a project's. Quitting OWN DevKit ends every job,
// and waits until these are done.

import (
	"context"
	"sync"
	"time"
)

// whole begins such a stretch of work, with a context of its own that ending
// the jobs doesn't end. When they've been ended already, it doesn't begin.
func (s *Stack) whole(ctx context.Context) (_ context.Context, done func(), err error) {
	s.halfway.Add(1)
	done = sync.OnceFunc(func() { s.halfway.Add(-1) })
	if err := ctx.Err(); err != nil { // (asked once it counts: Finish then waits, or this sees that it's over)
		done()
		return nil, nil, err
	}
	return context.WithoutCancel(ctx), done, nil
}

// Finish waits for the work that has begun and has to be done: ten minutes
// at most, should something hang.
func (s *Stack) Finish() {
	for until := time.Now().Add(10 * time.Minute); s.halfway.Load() > 0 && time.Now().Before(until); {
		time.Sleep(100 * time.Millisecond)
	}
}
