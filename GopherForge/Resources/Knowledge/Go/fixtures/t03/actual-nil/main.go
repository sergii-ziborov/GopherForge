// T03 variant — returning the literal nil gives a nil interface: no dynamic type, err == nil is true.
package main

import "fmt"

type MyError struct{}

func (*MyError) Error() string { return "failed" }

func find(ok bool) error {
	if !ok {
		return &MyError{}
	}
	return nil
}

func main() {
	err := find(true)
	fmt.Printf("%T %v\n", err, err == nil)
}
