package requestgroup

import "sync"

// Group joins the work of a single request. Its zero value is ready to use.
type Group struct {
	// Cancel, when set, stops outstanding work on the first panic.
	Cancel  func()
	workers sync.WaitGroup
	once    sync.Once
	caught  any
}

// Go runs work alongside the caller.
func (g *Group) Go(work func()) {
	g.workers.Go(func() {
		defer func() {
			if v := recover(); v != nil {
				g.once.Do(func() {
					g.caught = v
					if g.Cancel != nil {
						g.Cancel()
					}
				})
			}
		}()
		work()
	})
}

// Wait waits for all work and propagates the first panic to the caller.
func (g *Group) Wait() {
	g.workers.Wait()
	if g.caught != nil {
		panic(g.caught)
	}
}
