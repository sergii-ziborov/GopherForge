// go.semantics.174 — ParseInLocation reads the clock time in the given zone.
package main

import (
	"fmt"
	"time"
)

func main() {
	const layout = "2006-01-02 15:04"
	zone := time.FixedZone("UTC+2", 2*60*60)
	t, _ := time.ParseInLocation(layout, "2026-03-01 09:00", zone)
	fmt.Println(t)
	fmt.Println(t.UTC())
}
