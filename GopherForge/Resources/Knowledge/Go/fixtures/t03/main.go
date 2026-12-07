// T03 — returning a nil *MyError as error gives a non-nil interface: err == nil is false.
package main

import "fmt"

type MyError struct{}

func (*MyError) Error() string { return "failed" }

func find(ok bool) error {
	var e *MyError
	if !ok {
		e = &MyError{}
	}
	return e
}

func main() {
	err := find(true)
	fmt.Printf("%T %v\n", err, err == nil)
}
