// go.semantics.141 contrast — go through the exported method instead.
package main

import (
	"fmt"

	"knowledge.example/c141/lib"
)

func main() {
	cfg := lib.Config{Name: "api"}
	cfg.SetRetries(3)
	fmt.Println(cfg)
}
