// go.semantics.125 — the range value is a copy of each element; changing it leaves the slice untouched.
package main

import "fmt"

type User struct {
	Name   string
	Visits int
}

func main() {
	users := []User{{"ann", 0}, {"bob", 0}}
	for _, u := range users {
		u.Visits++ // u is a copy of users[i]
	}
	fmt.Println(users)

	for i := range users {
		users[i].Visits++ // writes the element in place, copies nothing
	}
	fmt.Println(users)
}
