// go.semantics.191 (contrast) — ValueOf(&x).Elem() refers to x itself and is settable.
package main

import (
	"fmt"
	"reflect"
)

func main() {
	x := 1
	v := reflect.ValueOf(&x).Elem()
	fmt.Println("CanSet:", v.CanSet())
	v.SetInt(2)
	fmt.Println(x)
}
