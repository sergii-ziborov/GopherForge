// Contrast for go.semantics.094: DisallowUnknownFields makes Decode reject the
// unknown key instead of ignoring it.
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
	dec := json.NewDecoder(strings.NewReader(in))
	dec.DisallowUnknownFields()
	var u User
	err := dec.Decode(&u)
	fmt.Println(err)
}
