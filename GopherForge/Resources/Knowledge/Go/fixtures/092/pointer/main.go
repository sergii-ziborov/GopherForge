// Contrast for go.semantics.092: with a pointer field, omitempty drops only
// the nil pointer, so an explicit zero survives as "n":0.
package main

import (
	"encoding/json"
	"fmt"
)

type S struct {
	N *int `json:"n,omitempty"`
}

func main() {
	zero := 0
	set, _ := json.Marshal(S{N: &zero})
	unset, _ := json.Marshal(S{})
	fmt.Println(string(set), string(unset))
}
