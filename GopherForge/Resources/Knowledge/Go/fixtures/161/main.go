// go.semantics.161 — encoding/json sees only exported fields; a tag on an unexported field changes nothing.
package main

import (
	"encoding/json"
	"fmt"
)

type User struct {
	Name string `json:"name"`
	age  int    `json:"age"`
}

func main() {
	b, err := json.Marshal(User{"Ann", 30})
	fmt.Println(string(b), err)
}
