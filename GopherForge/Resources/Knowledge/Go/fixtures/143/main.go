// go.semantics.143 — a zero value is only "ready to use" if every field's zero value is: a nil map field breaks it.
package main

import (
	"fmt"
	"sync"
)

// Registry is documented as "the zero value is ready to use", like sync.Mutex.
type Registry struct {
	mu sync.Mutex
	m  map[string]int
}

func (r *Registry) Add(k string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.m[k]++ // r.m is nil in a zero Registry
}

func main() {
	var r Registry
	r.Add("a")
	fmt.Println(r.m)
}
