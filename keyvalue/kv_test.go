package keyvalue

import (
	"strconv"
	"sync"
	"testing"
	"time"
)

// fakeClock позволяет «перематывать» время в тестах без time.Sleep.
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

func newWithFakeClock() (*Store, *fakeClock) {
	fc := &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	s := New()
	s.now = fc.Now // в Store должно быть поле now func() time.Time
	return s, fc
}

// ---------- Шаг 1: базовые операции и TTL ----------

func TestSetGet(t *testing.T) {
	s, _ := newWithFakeClock()
	s.Set("a", "1", time.Minute)
	if v, ok := s.Get("a"); !ok || v != "1" {
		t.Fatalf("Get(a) = %q, %v; ждали \"1\", true", v, ok)
	}
	if _, ok := s.Get("missing"); ok {
		t.Fatal("Get несуществующего ключа должен вернуть ok=false")
	}
}

func TestOverwrite(t *testing.T) {
	s, _ := newWithFakeClock()
	s.Set("a", "1", time.Minute)
	s.Set("a", "2", time.Minute)
	if v, _ := s.Get("a"); v != "2" {
		t.Fatalf("Get(a) = %q; ждали \"2\"", v)
	}
}

func TestDelete(t *testing.T) {
	s, _ := newWithFakeClock()
	s.Set("a", "1", time.Minute)
	s.Delete("a")
	if _, ok := s.Get("a"); ok {
		t.Fatal("после Delete ключа быть не должно")
	}
	s.Delete("missing") // не должно паниковать
}

func TestExpires(t *testing.T) {
	s, fc := newWithFakeClock()
	s.Set("a", "1", 10*time.Second)
	fc.Advance(9 * time.Second)
	if _, ok := s.Get("a"); !ok {
		t.Fatal("через 9с запись ещё жива")
	}
	fc.Advance(1 * time.Second) // ровно 10с: уже истекла
	if _, ok := s.Get("a"); ok {
		t.Fatal("через 10с запись должна истечь")
	}
}

func TestZeroTTLMeansForever(t *testing.T) {
	s, fc := newWithFakeClock()
	s.Set("a", "1", 0)
	fc.Advance(1000 * time.Hour)
	if _, ok := s.Get("a"); !ok {
		t.Fatal("ttl <= 0 значит «без срока»")
	}
}

func TestSetResetsTTL(t *testing.T) {
	s, fc := newWithFakeClock()
	s.Set("a", "1", 10*time.Second)
	fc.Advance(8 * time.Second)
	s.Set("a", "2", 10*time.Second) // новый срок от текущего момента
	fc.Advance(8 * time.Second)
	if v, ok := s.Get("a"); !ok || v != "2" {
		t.Fatalf("Get(a) = %q, %v; повторный Set должен обновить срок", v, ok)
	}
}

// ---------- Шаг 2: безопасность для горутин (запускать с -race) ----------

func TestConcurrentAccess(t *testing.T) {
	s := New()
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 1000; i++ {
				k := strconv.Itoa(i % 50)
				s.Set(k, "v", time.Millisecond*time.Duration(i%3))
				s.Get(k)
				if i%10 == 0 {
					s.Delete(k)
				}
			}
		}(g)
	}
	wg.Wait()
}

// ---------- Шаг 3: очистка истёкших записей ----------

func TestDeleteExpired(t *testing.T) {
	s, fc := newWithFakeClock()
	s.Set("short", "1", time.Second)
	s.Set("long", "2", time.Hour)
	s.Set("forever", "3", 0)
	fc.Advance(2 * time.Second)
	s.DeleteExpired()
	if n := s.Len(); n != 2 {
		t.Fatalf("Len() = %d после DeleteExpired; ждали 2", n)
	}
}

func TestJanitor(t *testing.T) {
	s := New() // реальное время
	s.Set("a", "1", 10*time.Millisecond)
	s.StartJanitor(5 * time.Millisecond)
	defer s.Close()

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if s.Len() == 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("фоновая очистка не удалила запись, Len() = %d", s.Len())
}

func TestCloseStopsJanitor(t *testing.T) {
	s := New()
	s.StartJanitor(time.Millisecond)
	done := make(chan struct{})
	go func() {
		s.Close() // должен дождаться остановки горутины и вернуться
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Close не вернулся за секунду: горутина-уборщик не останавливается")
	}
}
