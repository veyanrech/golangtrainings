package mutex

import (
	"sync/atomic"
	"testing"
	"time"
)

// runWithTimeout runs f in its own goroutine so a deadlock inside the lock
// under test fails the test instead of hanging it. f must use t.Error, not
// t.Fatal, because it runs off the test goroutine.
func runWithTimeout(t *testing.T, d time.Duration, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("timed out after %v (deadlock?)", d)
	}
}

// waitAll waits for n signals on done. Channels are used instead of a
// WaitGroup to keep the package free of the sync package.
func waitAll(done <-chan struct{}, n int) {
	for i := 0; i < n; i++ {
		<-done
	}
}

// A writer must block while a reader holds the lock and get in once the
// reader releases it. (The first version of RWMutex deadlocked here.)
func TestWriterWaitsForReader(t *testing.T) {
	runWithTimeout(t, 5*time.Second, func() {
		rw := NewRWMutex()
		rw.RLock()

		got := make(chan struct{})
		finished := make(chan struct{})
		go func() {
			rw.Lock()
			close(got)
			rw.Unlock()
			close(finished)
		}()

		select {
		case <-got:
			t.Error("writer acquired the lock while a reader still held it")
		case <-time.After(50 * time.Millisecond):
		}

		rw.RUnlock()
		<-finished
	})
}

// Plain mutual exclusion: counter is deliberately unsynchronised, so run this
// with -race. Lost updates or a race report mean readers and writers overlapped.
func TestExclusion(t *testing.T) {
	const pairs, iters = 20, 200

	rw := NewRWMutex()
	counter := 0
	done := make(chan struct{})
	for i := 0; i < pairs; i++ {
		go func() {
			for j := 0; j < iters; j++ {
				rw.Lock()
				counter++
				rw.Unlock()
			}
			done <- struct{}{}
		}()
		go func() {
			for j := 0; j < iters; j++ {
				rw.RLock()
				_ = counter
				rw.RUnlock()
			}
			done <- struct{}{}
		}()
	}

	runWithTimeout(t, 10*time.Second, func() { waitAll(done, pairs*2) })
	if want := pairs * iters; counter != want {
		t.Fatalf("lost updates: counter = %d, want %d", counter, want)
	}
}

// Observes the lock from outside with atomics: never two writers, never a
// writer together with a reader, and readers really do overlap.
func TestReadersShareWritersExclude(t *testing.T) {
	const pairs, iters = 10, 300

	rw := NewRWMutex()
	var readers, writers, maxReaders, violations int32
	done := make(chan struct{})
	for i := 0; i < pairs; i++ {
		go func() {
			for j := 0; j < iters; j++ {
				rw.Lock()
				if atomic.AddInt32(&writers, 1) != 1 || atomic.LoadInt32(&readers) != 0 {
					atomic.AddInt32(&violations, 1)
				}
				atomic.AddInt32(&writers, -1)
				rw.Unlock()
			}
			done <- struct{}{}
		}()
		go func() {
			for j := 0; j < iters; j++ {
				rw.RLock()
				n := atomic.AddInt32(&readers, 1)
				for {
					m := atomic.LoadInt32(&maxReaders)
					if n <= m || atomic.CompareAndSwapInt32(&maxReaders, m, n) {
						break
					}
				}
				if atomic.LoadInt32(&writers) != 0 {
					atomic.AddInt32(&violations, 1)
				}
				time.Sleep(time.Microsecond) // widen the window so readers overlap
				atomic.AddInt32(&readers, -1)
				rw.RUnlock()
			}
			done <- struct{}{}
		}()
	}

	runWithTimeout(t, 20*time.Second, func() { waitAll(done, pairs*2) })
	if violations != 0 {
		t.Fatalf("%d invariant violations", violations)
	}
	if maxReaders < 2 {
		t.Errorf("readers never overlapped (max concurrent = %d); RLock is behaving like an exclusive lock", maxReaders)
	}
	t.Logf("max concurrent readers observed: %d", maxReaders)
}
