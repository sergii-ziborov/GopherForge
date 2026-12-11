// go.semantics.168 — with one embedded struct its fields are promoted into the outer object.
package main

import (
	"encoding/json"
	"fmt"
)

type A struct{ ID int }

type Item struct {
	A
	Name string
}

func main() {
	b, _ := json.Marshal(Item{A{1}, "pen"})
	fmt.Println(string(b))
}
