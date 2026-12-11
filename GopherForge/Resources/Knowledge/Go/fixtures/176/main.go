// go.semantics.176 — Duration.Round rounds halves away from zero; Duration.Truncate rounds toward zero.
package main

import (
	"fmt"
	"time"
)

func main() {
	d := 1500 * time.Millisecond
	fmt.Println(d.Round(time.Second))
	fmt.Println(d.Truncate(time.Second))
	fmt.Println((-d).Round(time.Second))
	fmt.Println((-d).Truncate(time.Second))
}
