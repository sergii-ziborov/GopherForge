// go.semantics.092 — encoding/json (v1) omitempty drops a zero int, even one set on purpose.
package main

import (
	"encoding/json"
	"fmt"
)

type S struct {
	N int `json:"n,omitempty"`
}

func main() {
	b, _ := json.Marshal(S{N: 0})
	fmt.Println(string(b))
}
