// Contrast for go.semantics.046: moving the body into its own function makes
// each defer run at the end of that call, so at most one resource is open.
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
		processOne()
	}
}

func processOne() {
	r := acquire()
	defer r.Close()
	use(r)
}

func main() {
	process(1000)
	fmt.Println("peak open:", peak)
	fmt.Println("open after return:", open)
}
