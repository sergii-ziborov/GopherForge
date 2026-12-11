// go.semantics.179 — since Go 1.23 Reset (and Stop) guarantee no stale value from before the call is received.
package main

import (
	"fmt"
	"time"
)

func main() {
	t := time.NewTimer(time.Millisecond)
	time.Sleep(20 * time.Millisecond) // the timer has expired
	t.Reset(time.Hour)
	select {
	case <-t.C:
		fmt.Println("stale tick")
	default:
		fmt.Println("nothing ready")
	}
	fmt.Println("cap(t.C):", cap(t.C))
}
