// go.semantics.091 — encoding/json (v1) defaults: a nil slice encodes as null, an empty non-nil slice as [].
package main

import (
	"encoding/json"
	"fmt"
)

func main() {
	a, _ := json.Marshal([]int(nil))
	b, _ := json.Marshal([]int{})
	fmt.Println(string(a), string(b))
}
