// go.semantics.101 (contrast) — assigning with = sets the named result, so the bare return reports it.
package main

import (
	"errors"
	"fmt"
)

func write() error { return errors.New("disk full") }

func save() (err error) {
	if err = write(); err != nil {
		return
	}
	return nil
}

func main() {
	fmt.Println(save())
}
