// go.semantics.098 — == on time.Time also compares location and monotonic reading; Equal compares instants.
package main

import (
	"fmt"
	"time"
)

func main() {
	utc := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	zone := time.FixedZone("UTC+2", 2*60*60)
	local := utc.In(zone)
	fmt.Println(utc == local, utc.Equal(local))
}
