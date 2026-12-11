// go.semantics.171 — an int variable times time.Second is a mismatched-types compile error.
package main

import (
	"fmt"
	"time"
)

func main() {
	n := 5
	d := n * time.Second
	fmt.Println(d)
}
