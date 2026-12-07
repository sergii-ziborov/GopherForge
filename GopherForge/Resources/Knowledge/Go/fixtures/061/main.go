// go.semantics.061 — %w keeps the wrapped error reachable for errors.Is.
package main

import (
	"errors"
	"fmt"
)

func main() {
	base := errors.New("missing")
	err := fmt.Errorf("read: %w", base)
	fmt.Println(err)
	fmt.Println(errors.Is(err, base))
}
