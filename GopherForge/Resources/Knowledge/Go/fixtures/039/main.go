// go.semantics.039 — case nil matches only a nil interface; a typed nil pointer matches its own type.
package main

import "fmt"

func main() {
	var p *int
	for _, x := range []any{nil, p} {
		switch x.(type) {
		case nil:
			fmt.Println("nil")
		case *int:
			fmt.Println("*int")
		}
	}
}
