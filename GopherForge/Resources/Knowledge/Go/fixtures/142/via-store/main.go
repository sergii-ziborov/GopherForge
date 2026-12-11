// go.semantics.142 contrast — use the public package that owns internal/.
package main

import (
	"fmt"

	"knowledge.example/c142/store"
)

func main() {
	fmt.Println(store.Save("x"))
}
