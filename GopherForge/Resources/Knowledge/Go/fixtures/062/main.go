// go.semantics.062 — %v copies the cause's text but not the cause itself.
package main

import (
	"errors"
	"fmt"
)

func main() {
	base := errors.New("missing")
	err := fmt.Errorf("read: %v", base)
	fmt.Println(err, errors.Is(err, base))
}
