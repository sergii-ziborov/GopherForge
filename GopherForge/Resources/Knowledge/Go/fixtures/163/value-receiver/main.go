// go.semantics.163 — with a value receiver both Money and *Money implement json.Marshaler.
package main

import (
	"encoding/json"
	"fmt"
)

type Money struct{ Cents int }

func (m Money) MarshalJSON() ([]byte, error) {
	s := fmt.Sprintf("%.2f", float64(m.Cents)/100)
	return json.Marshal(s)
}

func main() {
	a, _ := json.Marshal(Money{250})
	b, _ := json.Marshal(&Money{250})
	fmt.Println(string(a), string(b))
}
