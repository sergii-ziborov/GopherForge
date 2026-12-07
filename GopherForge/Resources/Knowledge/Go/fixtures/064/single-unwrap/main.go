// Contrast for go.semantics.064: errors.Unwrap follows only Unwrap() error,
// so it returns nil for a joined error even though errors.Is finds both causes.
package main

import (
	"errors"
	"fmt"
)

func main() {
	errA := errors.New("disk full")
	errB := errors.New("quota exceeded")
	err := errors.Join(errA, errB)
	fmt.Println(errors.Unwrap(err) == nil)
}
