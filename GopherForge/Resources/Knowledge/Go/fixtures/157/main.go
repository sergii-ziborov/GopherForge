// go.semantics.157 — runtime.AddCleanup (like SetFinalizer) runs only after a GC finds the object unreachable, and never at program exit.
package main

import (
	"fmt"
	"runtime"
)

type Conn struct {
	id  int
	buf []byte
}

func main() {
	c := &Conn{id: 1, buf: make([]byte, 64)}
	runtime.AddCleanup(c, func(id int) {
		fmt.Println("closing conn", id)
	}, c.id)
	c = nil // unreachable now, but no GC cycle has run
	fmt.Println("exiting")
}
