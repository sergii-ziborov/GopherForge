// go.semantics.191 — reflect.ValueOf(x) holds a copy of x, so it is not settable; SetInt panics.
package main

import (
	"fmt"
	"reflect"
)

func main() {
	x := 1
	v := reflect.ValueOf(x)
	fmt.Println("CanSet:", v.CanSet())
	v.SetInt(2)
	fmt.Println(x)
}
