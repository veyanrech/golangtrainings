package keyvalue

import (
	"sync"
	"time"
)

type Store struct {
	now func() time.Time // обязательно: тесты подменяют часы, now = time.Now
	// остальное на ваше усмотрение
	items map[string]item

	janitorStopCh chan struct{}
	janitorDoneCh chan struct{}

	mu sync.RWMutex
}

type item struct {
	value   string
	expiry  time.Time
	forever bool
}

func New() *Store {
	return &Store{
		now:   time.Now,
		items: make(map[string]item),
	}
}
func (s *Store) Set(key, value string, ttl time.Duration) { // ttl <= 0 — без срока
	s.mu.Lock()
	defer s.mu.Unlock()

	s.items[key] = item{
		value:   value,
		expiry:  s.now().Add(ttl),
		forever: ttl <= 0,
	}
}
func (s *Store) Get(key string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	itemData, ok := s.items[key]
	if !ok {
		return "", false
	}

	if s.expired(itemData) {
		return "", false
	}

	return itemData.value, true
}
func (s *Store) expired(i item) bool {
	if i.forever {
		return false
	}
	return !s.now().Before(i.expiry)
}
func (s *Store) Delete(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.items, key)
}
func (s *Store) DeleteExpired() { // удаляет все истёкшие записи
	s.mu.Lock()
	defer s.mu.Unlock()

	for key, value := range s.items {
		if s.expired(value) {
			delete(s.items, key)
		}
	}
}
func (s *Store) Len() int { // сколько записей лежит физически, включая ещё не убранные истёкшие
	s.mu.RLock()
	defer s.mu.RUnlock()

	return len(s.items)
}

func (s *Store) StartJanitor(interval time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.janitorStopCh != nil {
		return
	}

	stop := make(chan struct{})
	done := make(chan struct{})

	s.janitorStopCh = stop
	s.janitorDoneCh = done

	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		for {
			select {
			case <-stop:
				ticker.Stop()
				return
			case <-ticker.C:
				s.DeleteExpired()
			}
		}
	}()
}

func (s *Store) Close() {
	s.mu.Lock()

	if s.janitorStopCh == nil {
		s.mu.Unlock()
		return
	}

	stop, done := s.janitorStopCh, s.janitorDoneCh
	s.janitorStopCh, s.janitorDoneCh = nil, nil

	close(stop)
	s.mu.Unlock()
	<-done
}
