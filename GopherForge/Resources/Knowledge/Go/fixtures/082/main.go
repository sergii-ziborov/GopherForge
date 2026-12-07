// go.semantics.082 — time.Sleep is not synchronization: reading x after a sleep is still a data race.
package main

import (
	"fmt"
	"time"
)

func main() {
	var x int
	go func() { x = 42 }()
	time.Sleep(10 * time.Millisecond) // elapsed time orders nothing
	fmt.Println(x)                    // often prints 42; go run -race reports the race
}
