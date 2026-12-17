package ratelimit

import (
	"sync"
	"time"
)

type Limiter struct {
	now  func() time.Time // тесты подменяют часы
	last time.Time        // момент последнего пополнения; тесты его выставляют
	// остальное на ваше усмотрение

	tokens float64
	rate   float64
	burst  float64

	mu sync.RWMutex
}

func New(rate float64, burst int) *Limiter { // корзина стартует полной

	l := &Limiter{
		now:    time.Now,
		burst:  float64(burst),
		tokens: float64(burst),
		mu:     sync.RWMutex{},
		rate:   rate,
	}

	l.last = l.now()

	return l

}

func (l *Limiter) Allow() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()

	timeHasPassed := now.Sub(l.last).Seconds()

	tokensWeHave := l.tokens + timeHasPassed*l.rate

	if tokensWeHave > l.burst {
		tokensWeHave = l.burst
	}

	l.last = now
	if tokensWeHave >= 1 {
		l.tokens = tokensWeHave - 1
		return true
	}

	l.tokens = tokensWeHave

	return false
}

// Шаг 2
type MultiLimiter struct {
	now func() time.Time // корзины клиентов берут время отсюда

	rate  float64
	burst int

	clients map[string]*Limiter

	clientsMu sync.RWMutex
}

func NewMulti(rate float64, burst int) *MultiLimiter {
	return &MultiLimiter{

		now: time.Now,

		rate:  rate,
		burst: burst,

		clients: make(map[string]*Limiter),

		clientsMu: sync.RWMutex{},
	}
}
func (m *MultiLimiter) Allow(clientID string) bool {
	m.clientsMu.Lock()

	clientLimiter, ok := m.clients[clientID]
	if !ok {
		clientLimiter = New(m.rate, m.burst)
		clientLimiter.now = m.now
		clientLimiter.last = m.now()
		m.clients[clientID] = clientLimiter
	}

	m.clientsMu.Unlock()

	return clientLimiter.Allow()
}

// Шаг 3
func (m *MultiLimiter) Cleanup(idle time.Duration) { // забыть клиентов, неактивных дольше idle
	m.clientsMu.Lock()
	defer m.clientsMu.Unlock()
	for k, v := range m.clients {
		v.mu.Lock()
		if v.now().Sub(v.last) > idle {
			v.mu.Unlock()
			delete(m.clients, k)
		} else {
			v.mu.Unlock()
		}
	}
}

func (m *MultiLimiter) Len() int {
	m.clientsMu.RLock()
	defer m.clientsMu.RUnlock()
	return len(m.clients)
}
