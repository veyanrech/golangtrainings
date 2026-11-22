package lru

import "sync"

/*
	thoughts on implementing an LRU cache in Go
	i can use map to store actual data and array to store order,
	but if i want to update the freshness of the data i need to move it to the front of the array, which is inefficient.

	i can use double linked list - to store the order, map is for data
*/

type LRUCache struct {
	capacity int
	data     map[string]*Node
	tail     *Node
	head     *Node
	mutex    *sync.Mutex
}

type Node struct {
	Value int
	Key   string
	Next  *Node
	Prev  *Node
}

func New(cap int) *LRUCache {

	if cap < 1 {
		return nil
	}

	lruc := &LRUCache{
		capacity: cap,
		data:     make(map[string]*Node, cap),
		mutex:    &sync.Mutex{},
		head:     &Node{},
		tail:     &Node{},
	}
	lruc.head.Next = lruc.tail
	lruc.tail.Prev = lruc.head

	return lruc
}

func (c *LRUCache) Put(key string, data int) {

	c.mutex.Lock()
	defer c.mutex.Unlock()

	node := &Node{
		Key:   key,
		Value: data,
	}

	v, ok := c.data[key]
	if ok {
		// update the existing node
		c.data[key].Value = data

		c.removeNode(v)

		// move the node to the front (newest)
		c.pushFront(v)

		return
	}

	if !ok {
		if len(c.data) == c.capacity {
			// remove the oldest node
			oldest := c.tail.Prev
			c.removeNode(oldest)
			delete(c.data, oldest.Key)

			//add new to the front (newest)
			c.pushFront(node)
			c.data[key] = node
			return
		}
		// if not at capacity, just add to the front
		c.pushFront(node)
		c.data[key] = node
	}
}

func (c *LRUCache) Get(key string) (int, bool) {

	c.mutex.Lock()
	defer c.mutex.Unlock()

	v, ok := c.data[key]
	if !ok {
		return 0, false
	}

	//move to the front
	c.removeNode(v)

	c.pushFront(v)

	return v.Value, true
}

func (c *LRUCache) Len() int {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return len(c.data)
}

func (c *LRUCache) removeNode(n *Node) {
	n.Prev.Next = n.Next
	n.Next.Prev = n.Prev
}

func (c *LRUCache) pushFront(n *Node) {
	n.Next = c.head.Next
	n.Prev = c.head
	c.head.Next.Prev = n
	c.head.Next = n
}
