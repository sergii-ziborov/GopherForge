// go.semantics.042 — a deferred closure reads the captured variable when it runs, not when it is deferred.
package main

import "fmt"

func main() {
	x := 1
	defer func() { fmt.Println(x) }()
	x = 2
}
