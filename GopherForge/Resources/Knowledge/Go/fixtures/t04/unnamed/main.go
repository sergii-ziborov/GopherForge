// T04 variant — with an unnamed result, return x copies 2 out before the defers run; x *= 10 changes only x.
package main

import "fmt"

func f() int {
	x := 1
	defer fmt.Println("arg:", x)
	defer func() { fmt.Println("closure:", x) }()
	defer func() { x *= 10 }()
	x = 2
	return x
}

func main() {
	fmt.Println("f:", f())
}
