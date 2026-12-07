// Contrast for go.semantics.093: float64 cannot hold every large integer, so
// an ID above 2^53 changes; Decoder.UseNumber keeps the exact literal.
package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

const id = "9007199254740993" // 2^53 + 1

func main() {
	var lossy any
	if err := json.Unmarshal([]byte(id), &lossy); err != nil {
		panic(err)
	}
	fmt.Printf("%T %.0f\n", lossy, lossy)

	dec := json.NewDecoder(strings.NewReader(id))
	dec.UseNumber()
	var exact any
	if err := dec.Decode(&exact); err != nil {
		panic(err)
	}
	fmt.Printf("%T %v\n", exact, exact)
}
