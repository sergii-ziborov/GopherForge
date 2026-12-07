// go.semantics.063 — errors.As needs a pointer to the variable it should fill.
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
	if errors.As(err, &pe) {
		fmt.Println(pe.Op, pe.Path)
	}

	// Go 1.26+: AsType returns the match directly.
	if pe, ok := errors.AsType[*os.PathError](err); ok {
		fmt.Println(pe.Err)
	}
}
