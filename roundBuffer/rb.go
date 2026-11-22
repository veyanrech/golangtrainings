package roundbuffer

func New[T any](size int) *RoundBuffer[T] {

	if size <= 0 {
		panic("WRONG SIZE")
	}

	return &RoundBuffer[T]{
		data: make([]T, size, size),
		cap:  size,
	}
}

// fifo buffer
type RoundBuffer[T any] struct {
	data []T
	size int
	head int //every new element will be a head
	tail int //oldest element, first out
	cap  int //capacity of the buffer
}

// add to the end of the buffer
func (rb *RoundBuffer[T]) Push(value T) (evicted T, ok bool) {

	if rb.size == rb.cap {
		evicted = rb.data[rb.tail]
		rb.tail = (rb.tail + 1) % rb.cap
		rb.size--
		ok = true
	}

	rb.data[rb.head] = value
	rb.head = (rb.head + 1) % rb.cap
	rb.size++

	return evicted, ok
}

// remove the oldest FIFO
func (rb *RoundBuffer[T]) Pop() (v T, ok bool) {

	if rb.size == 0 {
		return v, false
	}

	v = rb.data[rb.tail]

	rb.data[rb.tail] = *new(T) // clear the slot

	rb.tail = (rb.tail + 1) % rb.cap

	ok = true

	rb.size--
	return v, ok
}

// get the oldest, no delete
func (rb *RoundBuffer[T]) Peek() (T, bool) {

	if rb.size == 0 {
		var zero T
		return zero, false
	}

	return rb.data[rb.tail], true

}

func (rb *RoundBuffer[T]) Len() int {
	return rb.size
}

func (rb *RoundBuffer[T]) Cap() int {
	return rb.cap
}

func (rb *RoundBuffer[T]) Snapshot() []T {
	snapshot := make([]T, rb.Len())
	for i := 0; i < rb.Len(); i++ {
		snapshot[i] = rb.data[(rb.tail+i)%rb.cap]
	}
	return snapshot
}
