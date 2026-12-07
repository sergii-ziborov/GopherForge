// go.semantics.093 — encoding/json (v1) decodes a JSON number into an any as float64.
package main

import (
	"encoding/json"
	"fmt"
)

func main() {
	var v any
	err := json.Unmarshal([]byte("123"), &v)
	fmt.Printf("%T %v %v\n", v, v, err)
}
