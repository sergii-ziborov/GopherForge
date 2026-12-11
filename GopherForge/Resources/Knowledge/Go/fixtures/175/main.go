// go.semantics.175 — Time.Truncate works on absolute time since the zero time, so 24h means UTC midnight.
package main

import (
	"fmt"
	"time"
)

func main() {
	zone := time.FixedZone("UTC+5", 5*60*60)
	t := time.Date(2026, 3, 1, 10, 0, 0, 0, zone)
	fmt.Println(t.Truncate(24 * time.Hour))
}
