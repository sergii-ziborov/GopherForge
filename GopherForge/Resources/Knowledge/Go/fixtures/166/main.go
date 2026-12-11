// go.semantics.166 — json.Marshal sorts map keys, after turning integer keys into strings.
package main

import (
	"encoding/json"
	"fmt"
)

func main() {
	m := map[int]string{10: "x", 9: "y", 100: "z"}
	b, _ := json.Marshal(m)
	fmt.Println(string(b))
}
