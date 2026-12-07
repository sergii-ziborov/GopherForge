// go.semantics.003 — a constant must be representable in the type it is assigned to.
package main

import "fmt"

func main() {
	const n = 256
	var b uint8 = n
	fmt.Println(b)
}
