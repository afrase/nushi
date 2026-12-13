package assistant

import "sync"

// worker runs jobs one at a time, in the order they were added, on a
// goroutine of its own; adding never waits.
type worker struct {
	mu     sync.Mutex
	queue  []func()
	closed bool
	wake   chan struct{} // a job was added, or close was called
	ended  chan struct{} // run returned
}

// newWorker starts a worker.
func newWorker() *worker {
	w := &worker{wake: make(chan struct{}, 1), ended: make(chan struct{})}
	go w.run()
	return w
}

// add puts job at the end of the line; after close it is dropped.
func (w *worker) add(job func()) {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.queue = append(w.queue, job)
	w.mu.Unlock()
	w.poke()
}

// poke wakes run.
func (w *worker) poke() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// run runs the jobs until close, and those left then.
func (w *worker) run() {
	defer close(w.ended)
	for range w.wake {
		for {
			w.mu.Lock()
			if len(w.queue) == 0 {
				closed := w.closed
				w.mu.Unlock()
				if closed {
					return
				}
				break
			}
			job := w.queue[0]
			w.queue = w.queue[1:]
			w.mu.Unlock()
			job()
		}
	}
}

// settle waits until every job added before it has run.
func (w *worker) settle() {
	done := make(chan struct{})
	w.add(func() { close(done) })
	w.mu.Lock()
	closed := w.closed
	w.mu.Unlock()
	if !closed {
		<-done
	}
}

// close runs the jobs left and stops the worker; it returns once they
// ran. Calling it again does nothing.
func (w *worker) close() {
	w.mu.Lock()
	w.closed = true
	w.mu.Unlock()
	w.poke()
	<-w.ended
}
