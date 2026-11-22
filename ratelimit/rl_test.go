package ratelimit

import (
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.t
}

func (f *fakeClock) Advance(d time.Duration) {
	f.mu.Lock()
	f.t = f.t.Add(d)
	f.mu.Unlock()
}

func newClock() *fakeClock {
	return &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
}

func newLimiter(rate float64, burst int) (*Limiter, *fakeClock) {
	fc := newClock()
	l := New(rate, burst)
	l.now = fc.Now    // в Limiter должно быть поле now func() time.Time
	l.last = fc.Now() // и поле last time.Time — момент последнего пополнения
	return l, fc
}

func allowN(l *Limiter, n int) int {
	got := 0
	for i := 0; i < n; i++ {
		if l.Allow() {
			got++
		}
	}
	return got
}

// ---------- Шаг 1: один клиент ----------

func TestStartsFull(t *testing.T) {
	l, _ := newLimiter(1, 3)
	if got := allowN(l, 3); got != 3 {
		t.Fatalf("новый лимитер должен сразу пропустить burst=3, пропустил %d", got)
	}
}

func TestDeniesWhenEmpty(t *testing.T) {
	l, _ := newLimiter(1, 3)
	allowN(l, 3)
	if l.Allow() {
		t.Fatal("после исчерпания burst запрос должен быть отклонён")
	}
}

func TestRefill(t *testing.T) {
	l, fc := newLimiter(1, 3) // 1 токен в секунду
	allowN(l, 3)
	fc.Advance(time.Second)
	if !l.Allow() {
		t.Fatal("через 1с должен появиться 1 токен")
	}
	if l.Allow() {
		t.Fatal("токен был один, второй запрос должен быть отклонён")
	}
}

func TestPartialTokensAccumulate(t *testing.T) {
	l, fc := newLimiter(1, 1)
	allowN(l, 1)
	fc.Advance(500 * time.Millisecond)
	if l.Allow() {
		t.Fatal("через 0.5с токена ещё нет")
	}
	fc.Advance(500 * time.Millisecond)
	if !l.Allow() {
		t.Fatal("две половинки по 0.5с дают целый токен: отказ не должен «сжигать» накопленное")
	}
}

func TestFractionalRate(t *testing.T) {
	l, fc := newLimiter(0.5, 1) // 1 токен за 2 секунды
	allowN(l, 1)
	fc.Advance(time.Second)
	if l.Allow() {
		t.Fatal("при rate=0.5 через 1с токена ещё нет")
	}
	fc.Advance(time.Second)
	if !l.Allow() {
		t.Fatal("при rate=0.5 через 2с токен должен быть")
	}
}

func TestNoOverfill(t *testing.T) {
	l, fc := newLimiter(1, 2)
	fc.Advance(time.Hour)
	if got := allowN(l, 10); got != 2 {
		t.Fatalf("корзина не может накопить больше burst=2, пропущено %d", got)
	}
}

// Шаг 1б: под -race и с точным подсчётом.
func TestConcurrentExactCount(t *testing.T) {
	l := New(0.0001, 100) // пополнение пренебрежимо мало
	var allowed atomic.Int64
	var wg sync.WaitGroup
	for g := 0; g < 10; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				if l.Allow() {
					allowed.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	if n := allowed.Load(); n != 100 {
		t.Fatalf("500 параллельных запросов при burst=100: пропущено %d, ждали ровно 100", n)
	}
}

// ---------- Шаг 2: много клиентов ----------

func newMulti(rate float64, burst int) (*MultiLimiter, *fakeClock) {
	fc := newClock()
	m := NewMulti(rate, burst)
	m.now = fc.Now // корзины клиентов должны брать время из m.now
	return m, fc
}

func TestClientsAreIndependent(t *testing.T) {
	m, _ := newMulti(1, 2)
	m.Allow("a")
	m.Allow("a")
	if m.Allow("a") {
		t.Fatal("клиент a исчерпал свой burst")
	}
	if !m.Allow("b") {
		t.Fatal("клиент b не должен страдать из-за клиента a")
	}
}

func TestMultiRefill(t *testing.T) {
	m, fc := newMulti(1, 1)
	m.Allow("a")
	if m.Allow("a") {
		t.Fatal("корзина a пуста")
	}
	fc.Advance(time.Second)
	if !m.Allow("a") {
		t.Fatal("через 1с у a должен появиться токен")
	}
}

func TestMultiConcurrentExactCount(t *testing.T) {
	m := NewMulti(0.0001, 20)
	counts := make([]atomic.Int64, 5)
	var wg sync.WaitGroup
	for g := 0; g < 10; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				c := i % 5
				if m.Allow("client-" + strconv.Itoa(c)) {
					counts[c].Add(1)
				}
			}
		}()
	}
	wg.Wait()
	for c := range counts {
		if n := counts[c].Load(); n != 20 {
			t.Fatalf("client-%d: пропущено %d, ждали ровно 20", c, n)
		}
	}
}

// ---------- Шаг 3: забывать неактивных клиентов ----------

func TestCleanupIdle(t *testing.T) {
	m, fc := newMulti(1, 1)
	m.Allow("old")
	fc.Advance(10 * time.Minute)
	m.Allow("fresh")
	m.Cleanup(5 * time.Minute) // удалить тех, кто не обращался дольше 5 минут
	if n := m.Len(); n != 1 {
		t.Fatalf("Len() = %d после Cleanup; ждали 1 (остался только fresh)", n)
	}
}
