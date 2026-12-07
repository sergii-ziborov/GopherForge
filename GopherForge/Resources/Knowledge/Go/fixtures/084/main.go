// go.semantics.084 — a sync.Mutex must not be copied after first use; go vet's copylocks check reports the copy.
package main

import (
	"fmt"
	"sync"
)

type Stats struct {
	mu   sync.Mutex
	hits int
}

func report(s Stats) { // the parameter is a copy, mutex included
	fmt.Println(s.hits)
}

func main() {
	var s Stats
	s.mu.Lock()
	s.hits++
	s.mu.Unlock()
	report(s)
}
