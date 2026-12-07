// go.semantics.066 — Scanner.Bytes may be overwritten by the next Scan; copy to keep it.
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"strings"
)

func main() {
	sc := bufio.NewScanner(strings.NewReader("red\nblue\n"))
	sc.Buffer(make([]byte, 8), 8) // tiny buffer, so the next Scan reuses it
	sc.Scan()
	view := sc.Bytes()         // borrowed from the scanner
	owned := bytes.Clone(view) // an independent copy
	sc.Scan()

	// Only the copy is guaranteed. The documentation allows the borrowed
	// view to change, but does not promise that it will.
	fmt.Println("owned:", string(owned))
	fmt.Println("view still red:", string(view) == "red")
}
