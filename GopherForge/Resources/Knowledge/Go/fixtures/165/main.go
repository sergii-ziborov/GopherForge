// go.semantics.165 — encoding/json encodes []byte as a base64 string, other slices as arrays.
package main

import (
	"encoding/json"
	"fmt"
)

type Msg struct {
	Text []byte
	IDs  []int
}

func main() {
	b, _ := json.Marshal(Msg{[]byte("hi"), []int{1, 2}})
	fmt.Println(string(b))
}
