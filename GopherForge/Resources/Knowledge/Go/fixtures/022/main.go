// go.semantics.022 — range over a string yields the byte offset where each rune starts.
package main

import "fmt"

func main() {
	for i, r := range "éa" {
		fmt.Println(i, string(r))
	}
}
