// T04 — deferred arguments are saved early, closures read late, defers run LIFO and can change a named result.
package main

import "fmt"

func f() (n int) {
	x := 1
	defer fmt.Println("arg:", x)
	defer func() { fmt.Println("closure:", x) }()
	defer func() { n *= 10 }()
	x = 2
	return x
}

func main() {
	fmt.Println("f:", f())
}
