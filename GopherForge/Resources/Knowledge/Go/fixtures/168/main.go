// go.semantics.168 — two untagged embedded fields with the same name at the same depth are both omitted, silently.
package main

import (
	"encoding/json"
	"fmt"
)

type A struct{ ID int }
type B struct{ ID int }

type Item struct {
	A
	B
	Name string
}

func main() {
	b, _ := json.Marshal(Item{A{1}, B{2}, "pen"})
	fmt.Println(string(b))
}
