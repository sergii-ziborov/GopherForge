// go.semantics.148 — errors.New returns a distinct value each call: callers must compare with the exported sentinel, not its text.
package main

import (
	"errors"
	"fmt"
)

var ErrNotFound = errors.New("not found")

func find(id int) error {
	return fmt.Errorf("find %d: %w", id, ErrNotFound)
}

func main() {
	err := find(7)
	same := errors.New("not found")
	fmt.Println(errors.Is(err, same), errors.Is(err, ErrNotFound))
	fmt.Println(same == errors.New("not found"))
}
