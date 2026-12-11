// go.semantics.198 — a uintptr kept in a variable is just a number; converting it back to unsafe.Pointer is invalid.
package main

import (
	"fmt"
	"unsafe"
)

func main() {
	arr := [3]int32{10, 20, 30}
	addr := uintptr(unsafe.Pointer(&arr[0]))
	addr += unsafe.Sizeof(arr[0])
	p := (*int32)(unsafe.Pointer(addr))
	fmt.Println(*p)
}
