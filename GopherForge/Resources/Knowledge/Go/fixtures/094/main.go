// go.semantics.094 — encoding/json (v1) ignores unknown object keys when decoding into a struct, by default.
package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

type User struct {
	Name string `json:"name"`
}

func main() {
	in := `{"name":"Ann","admin":true}`
	var u User
	err := json.NewDecoder(strings.NewReader(in)).Decode(&u)
	fmt.Println(u.Name, err)
}
