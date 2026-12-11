// go.semantics.164 — encoding/json (v1) matches object keys to fields case-insensitively; the last matching key wins.
package main

import (
	"encoding/json"
	"fmt"
)

type User struct {
	Name string `json:"name"`
}

func main() {
	in := `{"name":"Ann","NAME":"Bob"}`
	var u User
	err := json.Unmarshal([]byte(in), &u)
	fmt.Println(u.Name, err)
}
