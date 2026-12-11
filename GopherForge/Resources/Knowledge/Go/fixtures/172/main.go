// go.semantics.172 — Duration.String prints h/m/s with zero units kept, and ms, µs or ns below one second.
package main

import (
	"fmt"
	"time"
)

func main() {
	a := 90 * time.Minute
	b := 1500 * time.Microsecond
	c := 2 * time.Hour
	fmt.Println(a, b, c)
	fmt.Printf("%d\n", a)
}
