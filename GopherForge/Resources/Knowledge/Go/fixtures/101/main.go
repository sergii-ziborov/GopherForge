// go.semantics.101 — a bare return cannot return a named result that an inner := has shadowed.
package main

import (
	"errors"
	"fmt"
)

func write() error { return errors.New("disk full") }

func save() (err error) {
	if err := write(); err != nil {
		return
	}
	return nil
}

func main() {
	fmt.Println(save())
}
