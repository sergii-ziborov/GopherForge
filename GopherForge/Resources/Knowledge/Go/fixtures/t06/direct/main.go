// T06 contrast — a map element is not addressable, so assigning to its field does not compile.
package main

import "fmt"

func main() {
	type V struct{ N int }
	m := map[string]V{"a": {}}
	m["a"].N++
	fmt.Println(m["a"].N)
}
