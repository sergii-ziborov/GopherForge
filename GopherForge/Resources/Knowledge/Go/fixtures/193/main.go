// go.semantics.193 — StructTag.Get returns the whole quoted value, options included; a malformed tag yields "".
package main

import (
	"fmt"
	"reflect"
)

type User struct {
	Name  string `json:"name,omitempty" db:"user_name"`
	Email string `json: "email"`
}

func main() {
	t := reflect.TypeOf(User{})
	name, _ := t.FieldByName("Name")
	email, _ := t.FieldByName("Email")
	fmt.Printf("%q %q\n", name.Tag.Get("json"), name.Tag.Get("db"))
	fmt.Printf("%q\n", email.Tag.Get("json"))
}
