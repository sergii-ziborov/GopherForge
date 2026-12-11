// go.semantics.167 — the ,string tag option quotes a number on Marshal and requires the quotes on Unmarshal.
package main

import (
	"encoding/json"
	"fmt"
)

type Order struct {
	ID int64 `json:"id,string"`
}

func main() {
	b, _ := json.Marshal(Order{ID: 42})
	fmt.Println(string(b))

	var o Order
	err := json.Unmarshal([]byte(`{"id":42}`), &o)
	fmt.Println(err != nil)
}
