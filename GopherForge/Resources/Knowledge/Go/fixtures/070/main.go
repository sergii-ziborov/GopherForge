// go.semantics.070 — WithoutCancel keeps values but drops cancellation and the deadline.
package main

import (
	"context"
	"fmt"
	"time"
)

type requestID struct{}

func main() {
	base := context.WithValue(context.Background(), requestID{}, "req-7")
	parent, cancel := context.WithTimeout(base, time.Minute)
	child := context.WithoutCancel(parent)
	cancel()

	fmt.Println(parent.Err())
	fmt.Println(child.Err(), child.Done() == nil)
	_, hasDeadline := child.Deadline()
	fmt.Println("deadline:", hasDeadline, "value:", child.Value(requestID{}))
}
