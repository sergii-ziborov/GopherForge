// go.semantics.195 — reflect.DeepEqual treats a nil slice and an empty slice as different.
package main

import (
	"fmt"
	"reflect"
	"slices"
)

func main() {
	var a []int
	b := []int{}
	fmt.Println(len(a) == len(b), reflect.DeepEqual(a, b), slices.Equal(a, b))
}
