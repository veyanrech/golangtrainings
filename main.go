package main

import (
	"fmt"
	"golangtrainings/internal/mutex"
	"sync"
	"time"
)

func main() {
	rwmutex := mutex.NewRWMutex()

	val := 1

	wg := &sync.WaitGroup{}

	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			rwmutex.Lock()
			val++
			time.Sleep(time.Millisecond)
			fmt.Println(fmt.Sprintf("write %d", val))
			rwmutex.Unlock()
		}
	}()

	go func() {
		defer wg.Done()
		for i := 0; i < 1000; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				rwmutex.RLock()
				fmt.Println(fmt.Sprintf("read %d", val))
				rwmutex.RUnlock()
			}()
		}
	}()

	wg.Wait()
}
