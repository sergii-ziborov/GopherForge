// go.semantics.171 — converting the count to Duration first makes the multiplication legal.
package main

import (
	"fmt"
	"time"
)

func main() {
	n := 5
	d := time.Duration(n) * time.Second
	fmt.Println(d)
}
