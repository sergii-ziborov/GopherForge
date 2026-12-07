// go.semantics.064 — errors.Is searches every error joined by errors.Join.
package main

import (
	"errors"
	"fmt"
)

func main() {
	errA := errors.New("disk full")
	errB := errors.New("quota exceeded")
	err := errors.Join(errA, errB)
	fmt.Println(errors.Is(err, errA), errors.Is(err, errB))
}
