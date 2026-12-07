// go.semantics.019 — a small subslice refers to the whole backing array; copy what must outlive it.
//
// Garbage collection is not observable here. The program prints only what the
// language guarantees: the view shares large's array and has its capacity,
// while the copy has its own 8-byte array.
package main

import "fmt"

func main() {
	large := make([]byte, 1<<20) // 1 MiB
	small := large[:8]
	fmt.Println(len(small), cap(small), &small[0] == &large[0])

	own := make([]byte, 8)
	copy(own, small)
	fmt.Println(len(own), cap(own), &own[0] == &large[0])
}
