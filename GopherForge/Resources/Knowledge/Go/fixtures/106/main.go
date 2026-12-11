// go.semantics.106 — fallthrough enters the next case without testing its condition.
package main

import "fmt"

func main() {
	x := 5
	switch {
	case x > 3:
		fmt.Print("a")
		fallthrough
	case x > 10:
		fmt.Print("b")
	case x > 0:
		fmt.Print("c")
	}
	fmt.Println()
}
