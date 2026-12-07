// Contrast for go.semantics.074: closing a nil channel panics too.
package main

func main() {
	var ch chan int
	close(ch)
}
