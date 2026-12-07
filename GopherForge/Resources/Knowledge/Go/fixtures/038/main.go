// go.semantics.038 — a pointer method can run with a nil receiver as long as it never dereferences it.
package main

import "fmt"

type Node struct{ next *Node }

func (n *Node) Len() int {
	if n == nil {
		return 0
	}
	return 1 + n.next.Len()
}

func main() {
	var n *Node
	fmt.Println(n.Len())
	fmt.Println((&Node{next: &Node{}}).Len())
}
