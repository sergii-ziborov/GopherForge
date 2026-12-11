// go.semantics.173 — layouts are written with the reference time; YYYY is not a token and 03 is a 12-hour hour.
package main

import (
	"fmt"
	"time"
)

func main() {
	t := time.Date(2026, 7, 9, 17, 30, 0, 0, time.UTC)
	fmt.Println(t.Format("YYYY-MM-DD"))
	fmt.Println(t.Format("2006-01-02 03:04"))
}
