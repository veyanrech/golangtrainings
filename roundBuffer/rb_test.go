package roundbuffer

import (
	"math/rand"
	"testing"
)

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func mustPanic(t *testing.T, name string, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatalf("%s: expected panic", name)
		}
	}()
	f()
}

func TestNewPanicsOnBadCapacity(t *testing.T) {
	mustPanic(t, "cap=0", func() { New[int](0) })
	mustPanic(t, "cap=-1", func() { New[int](-1) })
}

func TestEmpty(t *testing.T) {
	r := New[int](3)
	if r.Len() != 0 || r.Cap() != 3 {
		t.Fatalf("Len=%d Cap=%d", r.Len(), r.Cap())
	}
	if _, ok := r.Pop(); ok {
		t.Fatal("Pop on empty must return ok=false")
	}
	if _, ok := r.Peek(); ok {
		t.Fatal("Peek on empty must return ok=false")
	}
	if got := r.Snapshot(); len(got) != 0 {
		t.Fatalf("Snapshot on empty = %v", got)
	}
}

func TestFIFO(t *testing.T) {
	r := New[int](4)
	for i := 1; i <= 3; i++ {
		if _, was := r.Push(i); was {
			t.Fatalf("push %d: unexpected eviction", i)
		}
	}
	if r.Len() != 3 {
		t.Fatalf("Len=%d, want 3", r.Len())
	}
	for want := 1; want <= 3; want++ {
		v, ok := r.Pop()
		if !ok || v != want {
			t.Fatalf("Pop=(%d,%v), want (%d,true)", v, ok, want)
		}
	}
	if r.Len() != 0 {
		t.Fatalf("Len=%d, want 0", r.Len())
	}
}

func TestPeekDoesNotRemove(t *testing.T) {
	r := New[int](3)
	r.Push(10)
	r.Push(20)
	for i := 0; i < 3; i++ {
		v, ok := r.Peek()
		if !ok || v != 10 {
			t.Fatalf("Peek=(%d,%v), want (10,true)", v, ok)
		}
	}
	if r.Len() != 2 {
		t.Fatalf("Len=%d, want 2", r.Len())
	}
}

func TestOverwriteOldest(t *testing.T) {
	r := New[int](3)
	for i := 1; i <= 3; i++ {
		r.Push(i)
	}
	ev, was := r.Push(4)
	if !was || ev != 1 {
		t.Fatalf("Push(4) evicted=(%d,%v), want (1,true)", ev, was)
	}
	ev, was = r.Push(5)
	if !was || ev != 2 {
		t.Fatalf("Push(5) evicted=(%d,%v), want (2,true)", ev, was)
	}
	if r.Len() != 3 {
		t.Fatalf("Len=%d, want 3", r.Len())
	}
	if got := r.Snapshot(); !equal(got, []int{3, 4, 5}) {
		t.Fatalf("Snapshot=%v, want [3 4 5]", got)
	}
}

func TestWrapAround(t *testing.T) {
	r := New[int](3)
	r.Push(1)
	r.Push(2)
	r.Push(3)
	r.Pop()
	r.Pop()
	r.Push(4)
	r.Push(5) // индексы обошли круг
	if got := r.Snapshot(); !equal(got, []int{3, 4, 5}) {
		t.Fatalf("Snapshot=%v, want [3 4 5]", got)
	}
	for _, want := range []int{3, 4, 5} {
		if v, ok := r.Pop(); !ok || v != want {
			t.Fatalf("Pop=(%d,%v), want (%d,true)", v, ok, want)
		}
	}
}

func TestCapacityOne(t *testing.T) {
	r := New[int](1)
	if _, was := r.Push(1); was {
		t.Fatal("unexpected eviction")
	}
	ev, was := r.Push(2)
	if !was || ev != 1 {
		t.Fatalf("evicted=(%d,%v), want (1,true)", ev, was)
	}
	if v, ok := r.Pop(); !ok || v != 2 {
		t.Fatalf("Pop=(%d,%v), want (2,true)", v, ok)
	}
	if _, ok := r.Pop(); ok {
		t.Fatal("buffer must be empty")
	}
}

func TestZeroValueIsStorable(t *testing.T) {
	// 0 — валидное значение; различать «пусто» и «ноль» нужно по ok, а не по значению.
	r := New[int](2)
	r.Push(0)
	if v, ok := r.Pop(); !ok || v != 0 {
		t.Fatalf("Pop=(%d,%v), want (0,true)", v, ok)
	}
	r.Push(0)
	r.Push(0)
	if _, was := r.Push(0); !was {
		t.Fatal("eviction of a zero value must still report wasEvicted=true")
	}
}

func TestSnapshotIsCopy(t *testing.T) {
	r := New[int](3)
	r.Push(1)
	r.Push(2)
	s := r.Snapshot()
	s[0] = 999
	if got := r.Snapshot(); !equal(got, []int{1, 2}) {
		t.Fatalf("internal state corrupted via Snapshot: %v", got)
	}
}

// Сравнение с наивной моделью на слайсе: ловит ошибки на границах и в wrap-around.
func TestRandomAgainstModel(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for _, capacity := range []int{1, 2, 3, 7, 16} {
		r := New[int](capacity)
		var model []int
		for step := 0; step < 5000; step++ {
			if rng.Intn(3) < 2 { // Push чаще, чем Pop
				v := rng.Int()
				ev, was := r.Push(v)
				if len(model) == capacity {
					if !was || ev != model[0] {
						t.Fatalf("cap=%d step=%d: evicted=(%d,%v), want (%d,true)", capacity, step, ev, was, model[0])
					}
					model = model[1:]
				} else if was {
					t.Fatalf("cap=%d step=%d: unexpected eviction", capacity, step)
				}
				model = append(model, v)
			} else {
				v, ok := r.Pop()
				if len(model) == 0 {
					if ok {
						t.Fatalf("cap=%d step=%d: Pop on empty returned ok", capacity, step)
					}
				} else {
					if !ok || v != model[0] {
						t.Fatalf("cap=%d step=%d: Pop=(%d,%v), want (%d,true)", capacity, step, v, ok, model[0])
					}
					model = model[1:]
				}
			}
			if r.Len() != len(model) {
				t.Fatalf("cap=%d step=%d: Len=%d, want %d", capacity, step, r.Len(), len(model))
			}
			if got := r.Snapshot(); !equal(got, model) {
				t.Fatalf("cap=%d step=%d: Snapshot=%v, want %v", capacity, step, got, model)
			}
			if len(model) > 0 {
				if v, ok := r.Peek(); !ok || v != model[0] {
					t.Fatalf("cap=%d step=%d: Peek=(%d,%v), want (%d,true)", capacity, step, v, ok, model[0])
				}
			}
		}
	}
}

// Push/Pop в установившемся режиме не должны аллоцировать.
func TestNoAllocsInSteadyState(t *testing.T) {
	r := New[int](8)
	if r == nil {
		t.Skip("not implemented yet")
	}
	allocs := testing.AllocsPerRun(1000, func() {
		r.Push(1)
		r.Pop()
	})
	if allocs != 0 {
		t.Fatalf("allocs per Push+Pop = %v, want 0", allocs)
	}
}

func BenchmarkPushPop(b *testing.B) {
	r := New[int](1024)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r.Push(i)
		r.Pop()
	}
}
