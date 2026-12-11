// go.semantics.175 — building the date from its fields gives local midnight.
package main

import (
	"fmt"
	"time"
)

func main() {
	zone := time.FixedZone("UTC+5", 5*60*60)
	t := time.Date(2026, 3, 1, 10, 0, 0, 0, zone)
	y, m, d := t.Date()
	fmt.Println(time.Date(y, m, d, 0, 0, 0, 0, t.Location()))
}
