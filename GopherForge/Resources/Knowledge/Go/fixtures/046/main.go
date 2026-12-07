// go.semantics.046 — defers inside a loop run when the function returns, not at the end of each iteration.
package main

import "fmt"

// open counts resources acquired and not yet closed; peak is the most at once.
var open, peak int

type resource struct{}

func acquire() *resource {
	open++
	peak = max(peak, open)
	return &resource{}
}

func (r *resource) Close() { open-- }

func use(r *resource) {}

func process(n int) {
	for i := 0; i < n; i++ {
		r := acquire()
		defer r.Close()
		use(r)
	}
}

func main() {
	process(1000)
	fmt.Println("peak open:", peak)
	fmt.Println("open after return:", open)
}
