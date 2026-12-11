// go.semantics.126 — putting a []byte into a sync.Pool boxes its slice header into an any: one allocation per Put. Pool *[]byte instead.
package main

import (
	"fmt"
	"sync"
	"testing"
)

var data = []byte("payload")

var slices = sync.Pool{
	New: func() any { return make([]byte, 0, 1024) },
}

var pointers = sync.Pool{
	New: func() any { b := make([]byte, 0, 1024); return &b },
}

func main() {
	fmt.Println("[]byte pool:", testing.AllocsPerRun(100, func() {
		buf := slices.Get().([]byte)
		buf = append(buf[:0], data...)
		slices.Put(buf) // the 24-byte slice header is copied to the heap
	}))
	fmt.Println("*[]byte pool:", testing.AllocsPerRun(100, func() {
		bp := pointers.Get().(*[]byte)
		*bp = append((*bp)[:0], data...)
		pointers.Put(bp) // a pointer fits in an interface directly
	}))
}
