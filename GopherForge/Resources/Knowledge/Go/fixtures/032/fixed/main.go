// Contrast for go.semantics.032: returning a literal nil on the success path
// gives the caller an error with no dynamic type, which is nil.
package main

import "fmt"

type MyError struct{ Msg string }

func (e *MyError) Error() string { return e.Msg }

func check(fail bool) error {
	if fail {
		return &MyError{Msg: "check failed"}
	}
	return nil
}

func main() {
	err := check(false)
	fmt.Printf("%v %T\n", err != nil, err)
	fmt.Println(check(true))
}
