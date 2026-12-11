// go.semantics.143 contrast — create the map lazily, under the lock, so the zero value really works.
package main

import (
	"fmt"
	"sync"
)

type Registry struct {
	mu sync.Mutex
	m  map[string]int
}

func (r *Registry) Add(k string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.m == nil {
		r.m = make(map[string]int)
	}
	r.m[k]++
}

func main() {
	var r Registry
	r.Add("a")
	fmt.Println(r.m)
}
