// go.semantics.068 — a child context cannot outlive its parent's deadline.
package main

import (
	"context"
	"fmt"
	"time"
)

func main() {
	parent, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	child, stop := context.WithTimeout(parent, 10*time.Second)
	defer stop()

	pd, _ := parent.Deadline()
	cd, _ := child.Deadline()
	fmt.Println("same deadline:", cd.Equal(pd))

	<-child.Done() // returns after about 20 ms, not 10 s
	fmt.Println(child.Err())
}
