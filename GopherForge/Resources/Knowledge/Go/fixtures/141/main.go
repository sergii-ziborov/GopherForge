// go.semantics.141 — a lower-case field is unexported: another package cannot read or set it, even on an exported type.
package main

import (
	"fmt"

	"knowledge.example/c141/lib"
)

func main() {
	cfg := lib.Config{Name: "api"}
	cfg.retries = 3 // compile error: retries belongs to package lib
	fmt.Println(cfg.Name)
}
