// go.semantics.162 — omitempty never omits a struct such as time.Time; omitzero (Go 1.24) does.
package main

import (
	"encoding/json"
	"fmt"
	"time"
)

type Event struct {
	A time.Time `json:"a,omitempty"`
	B time.Time `json:"b,omitzero"`
}

func main() {
	b, _ := json.Marshal(Event{})
	fmt.Println(string(b))
}
