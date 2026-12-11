// go.semantics.192 — a defined type has its own Type, but its Kind is the kind of its underlying type.
package main

import (
	"fmt"
	"reflect"
)

type Celsius float64

func main() {
	var c any = Celsius(21.5)

	_, ok := c.(float64)
	t := reflect.TypeOf(c)
	fmt.Println(ok, t, t.Kind())
}
