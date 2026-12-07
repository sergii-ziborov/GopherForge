// go.semantics.032 — returning a nil *MyError as an error gives the caller a non-nil error.
package main

import "fmt"

type MyError struct{ Msg string }

func (e *MyError) Error() string { return e.Msg }

func check(fail bool) error {
	var e *MyError
	if fail {
		e = &MyError{Msg: "check failed"}
	}
	return e
}

func main() {
	err := check(false)
	fmt.Printf("%v %T\n", err != nil, err)
}
