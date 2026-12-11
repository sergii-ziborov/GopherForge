// go.semantics.158 — the memory limit is soft: the GC works harder to stay under it, but allocation never fails because of it.
package main

import (
	"fmt"
	"runtime"
	"runtime/debug"
)

func main() {
	// debug.SetMemoryLimit(-1) would only read the limit: math.MaxInt64 unless GOMEMLIMIT is set.
	debug.SetMemoryLimit(16 << 20) // 16 MiB

	data := make([]byte, 32<<20) // 32 MiB, kept live
	for i := range data {
		data[i] = 1
	}
	runtime.GC()
	fmt.Println(len(data)>>20, "MiB live") // reached: the limit did not stop the allocation
}
