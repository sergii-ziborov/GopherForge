// T01 variant — b starts at a[1], so its capacity ends at a's last cell and append overwrites a[3].
package main

import "fmt"

func main() {
	a := []int{10, 20, 30, 40}
	b := a[1:3]
	b = append(b, 99)
	fmt.Println(a[3], len(b), cap(b))
}
