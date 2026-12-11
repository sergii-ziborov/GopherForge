// go.semantics.199 — an unnamed []int is assignable to a defined slice type; two defined types are never assignable.
package main

import "fmt"

type IDs []int
type Ports []int

func main() {
	raw := []int{80, 443}
	var ids IDs = raw // ok: raw's type is unnamed
	var ports Ports = ids
	fmt.Println(ids, ports)
}
