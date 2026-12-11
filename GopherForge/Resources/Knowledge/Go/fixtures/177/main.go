// go.semantics.177 — AddDate normalizes like time.Date: 31 January + 1 month is 3 March (2026 is not a leap year).
package main

import (
	"fmt"
	"time"
)

func main() {
	t := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	next := t.AddDate(0, 1, 0)
	fmt.Println(next.Format(time.DateOnly))
}
