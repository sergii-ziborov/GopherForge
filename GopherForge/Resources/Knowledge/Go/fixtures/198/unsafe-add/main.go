// go.semantics.198 (contrast) — unsafe.Add does the arithmetic without leaving unsafe.Pointer.
package main

import (
	"fmt"
	"unsafe"
)

func main() {
	arr := [3]int32{10, 20, 30}
	p := (*int32)(unsafe.Add(unsafe.Pointer(&arr[0]), unsafe.Sizeof(arr[0])))
	fmt.Println(*p)
}
