// go.semantics.199 (contrast) — an explicit conversion works because the underlying types are identical.
package main

import "fmt"

type IDs []int
type Ports []int

func main() {
	raw := []int{80, 443}
	var ids IDs = raw // ok: raw's type is unnamed
	var ports Ports = Ports(ids)
	fmt.Println(ids, ports)
}
