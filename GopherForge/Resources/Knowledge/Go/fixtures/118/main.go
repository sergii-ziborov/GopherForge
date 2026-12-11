// go.semantics.118 — cancellation flows down to descendants, never up to the parent.
package main

import (
	"context"
	"fmt"
	"time"
)

func main() {
	root, stop := context.WithCancel(context.Background())
	defer stop()
	mid, cancelMid := context.WithCancel(root)
	leaf, cancelLeaf := context.WithTimeout(mid, time.Hour)
	defer cancelLeaf()
	cancelMid()
	fmt.Println(root.Err(), leaf.Err())
}
