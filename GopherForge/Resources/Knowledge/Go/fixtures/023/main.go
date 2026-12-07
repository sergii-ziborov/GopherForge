// go.semantics.023 — range yields U+FFFD for an invalid UTF-8 byte and advances one byte.
package main

import "fmt"

func main() {
	s := string([]byte{0xff, 'a'})
	for i, r := range s {
		fmt.Printf("%d %U\n", i, r)
	}
}
