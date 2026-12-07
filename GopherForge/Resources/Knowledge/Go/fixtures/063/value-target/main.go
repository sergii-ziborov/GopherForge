// Wrong on purpose, for go.semantics.063: passing pe instead of &pe gives As
// a nil *os.PathError it cannot assign through, so As panics.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

func load() error {
	cause := &os.PathError{Op: "open", Path: "app.toml", Err: fs.ErrNotExist}
	return fmt.Errorf("load config: %w", cause)
}

func main() {
	err := load()

	var pe *os.PathError
	if errors.As(err, pe) {
		fmt.Println(pe.Op, pe.Path)
	}
}
