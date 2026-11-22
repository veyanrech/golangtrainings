//go:build limits && unix

package mutex

// Tests for the three known limitations of the spin-based RWMutex:
// busy-waiting, writer starvation and silent misuse.
//
// They fail against the spin-based implementation on purpose, so they are
// behind a build tag and do not break a plain `go test ./...`. Run them with:
//
//	go test -race -tags limits -v ./internal/mutex/
//
// They pass against a queue-based implementation where blocked goroutines
// park on their own channel.

import (
	"syscall"
	"testing"
	"time"
)

func cpuTime() time.Duration {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		panic(err)
	}
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}

func mustPanic(t *testing.T, name string, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s: expected a panic", name)
		}
	}()
	f()
}

// Misuse should be reported, not silently corrupt the state.
func TestMisuseDetected(t *testing.T) {
	mustPanic(t, "RUnlock without RLock", func() { NewRWMutex().RUnlock() })
	mustPanic(t, "Unlock without Lock", func() { NewRWMutex().Unlock() })

	// The mutex must stay usable after a detected misuse.
	rw := NewRWMutex()
	mustPanic(t, "Unlock without Lock (2)", func() { rw.Unlock() })
	runWithTimeout(t, 2*time.Second, func() {
		rw.Lock()
		rw.Unlock()
		rw.RLock()
		rw.RUnlock()
	})
}

// Goroutines blocked on a held lock should be parked, not spinning.
func TestNoBusyWaiting(t *testing.T) {
	const window = 500 * time.Millisecond
	const budget = 100 * time.Millisecond // spinning burns ~1x-2x the window

	rw := NewRWMutex()
	rw.Lock()

	done := make(chan struct{})
	const waiters = 20
	for i := 0; i < waiters; i++ {
		go func() { rw.RLock(); rw.RUnlock(); done <- struct{}{} }()
		go func() { rw.Lock(); rw.Unlock(); done <- struct{}{} }()
	}

	time.Sleep(50 * time.Millisecond) // let everyone reach the wait
	before := cpuTime()
	time.Sleep(window)
	used := cpuTime() - before
	rw.Unlock()
	runWithTimeout(t, 10*time.Second, func() { waitAll(done, waiters*2) })

	t.Logf("CPU used while %d goroutines waited %v: %v", waiters*2, window, used)
	if used > budget {
		t.Errorf("waiting goroutines burned %v of CPU in %v; expected them to be parked (< %v)", used, window, budget)
	}
}

// With a constant flood of overlapping readers, a writer must get in after
// roughly one reader hold time, not whenever the reader count happens to hit 0.
func TestWriterNotStarved(t *testing.T) {
	const readers = 100
	const hold = 5 * time.Millisecond
	const limit = 100 * time.Millisecond

	rw := NewRWMutex()
	stop := make(chan struct{})
	exited := make(chan struct{})
	for i := 0; i < readers; i++ {
		go func(i int) {
			defer func() { exited <- struct{}{} }()
			time.Sleep(time.Duration(i) * 50 * time.Microsecond) // stagger so holds overlap
			for {
				select {
				case <-stop:
					return
				default:
				}
				rw.RLock()
				time.Sleep(hold)
				rw.RUnlock()
			}
		}(i)
	}
	time.Sleep(50 * time.Millisecond) // let the flood build up

	start := time.Now()
	got := make(chan struct{})
	go func() { rw.Lock(); rw.Unlock(); close(got) }()

	var waited time.Duration
	select {
	case <-got:
		waited = time.Since(start)
	case <-time.After(3 * time.Second):
		waited = 3 * time.Second
	}
	close(stop)
	<-got // the writer must get in eventually once the readers stop
	runWithTimeout(t, 10*time.Second, func() { waitAll(exited, readers) })

	t.Logf("writer waited %v under a flood of %d readers holding %v each", waited, readers, hold)
	if waited > limit {
		t.Errorf("writer waited %v (> %v); new readers are overtaking it", waited, limit)
	}
}
