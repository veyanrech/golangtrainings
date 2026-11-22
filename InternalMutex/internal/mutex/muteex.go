package mutex

type Mutex struct {
	mu chan struct{}
}

func NewMutex() *Mutex {
	return &Mutex{
		mu: make(chan struct{}, 1),
	}
}

func (m *Mutex) Lock() {
	m.mu <- struct{}{}
}

func (m *Mutex) Unlock() {
	<-m.mu
}

type RWMutex struct {
	mu        chan struct{}
	hasWriter bool
	readers   int
}

func NewRWMutex() *RWMutex {
	mu := make(chan struct{}, 1)
	mu <- struct{}{}
	return &RWMutex{
		mu: mu,
	}
}

func (rw *RWMutex) RLock() {
	for {
		<-rw.mu
		if rw.hasWriter {
			rw.mu <- struct{}{}
			continue
		}
		break
	}
	rw.readers++
	rw.mu <- struct{}{}
}

func (rw *RWMutex) RUnlock() {
	<-rw.mu
	rw.readers--
	rw.mu <- struct{}{}
}

func (rw *RWMutex) Lock() {
	for {
		<-rw.mu
		if rw.hasWriter || rw.readers > 0 {
			rw.mu <- struct{}{}
			continue
		}
		if !rw.hasWriter && rw.readers == 0 {
			rw.hasWriter = true
			break
		}
	}
	rw.mu <- struct{}{}
}

func (rw *RWMutex) Unlock() {
	<-rw.mu
	rw.hasWriter = false
	rw.mu <- struct{}{}
}
