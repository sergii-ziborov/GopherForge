// Contrast for go.semantics.041: a deferred closure has no arguments to save;
// it reads x when it runs, after x = 2.
package main

import "fmt"

func main() {
	x := 1
	defer func() { fmt.Println(x) }()
	x = 2
}
