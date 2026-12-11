// go.semantics.194 — reflect can read an unexported field but never set it, even through a pointer.
package main

import (
	"fmt"
	"reflect"
)

type Account struct {
	Owner   string
	balance int
}

func main() {
	a := Account{Owner: "ann", balance: 10}
	v := reflect.ValueOf(&a).Elem()
	f := v.FieldByName("balance")
	fmt.Println(f.Int(), f.CanSet())
	f.SetInt(1_000_000)
}
