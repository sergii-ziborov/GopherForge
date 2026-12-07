// go.semantics.071 — a receive from a nil channel is never ready: it blocks forever.
package main

import (
	"fmt"
	"time"
)

func main() {
	var ch chan int // declared, never made: ch is nil

	// select with default shows the receive cannot proceed now...
	select {
	case v := <-ch:
		fmt.Println("received", v)
	default:
		fmt.Println("default: nil receive not ready")
	}

	// ...and a short timeout shows it does not become ready later.
	select {
	case v := <-ch:
		fmt.Println("received", v)
	case <-time.After(20 * time.Millisecond):
		fmt.Println("timeout: nil receive still blocked")
	}
}
