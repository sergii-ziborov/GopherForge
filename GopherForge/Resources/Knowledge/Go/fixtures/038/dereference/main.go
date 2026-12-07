// Contrast for go.semantics.038: a method that reads a field through a nil
// receiver panics with a nil pointer dereference inside the method.
package main

import "fmt"

type Node struct {
	val  int
	next *Node
}

func (n *Node) Value() int { return n.val }

func main() {
	var n *Node
	fmt.Println(n.Value())
}
