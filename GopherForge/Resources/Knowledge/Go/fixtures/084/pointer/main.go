// Contrast for go.semantics.084: passing *Stats shares the one mutex, so the
// reader locks the same lock that guards hits.
package main

import (
	"fmt"
	"sync"
)

type Stats struct {
	mu   sync.Mutex
	hits int
}

func report(s *Stats) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fmt.Println(s.hits)
}

func main() {
	var s Stats
	s.mu.Lock()
	s.hits++
	s.mu.Unlock()
	report(&s)
}
