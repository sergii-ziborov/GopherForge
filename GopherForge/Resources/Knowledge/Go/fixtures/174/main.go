// go.semantics.174 — time.Parse without a zone in the input returns a time in UTC.
package main

import (
	"fmt"
	"time"
)

func main() {
	const layout = "2006-01-02 15:04"
	t, _ := time.Parse(layout, "2026-03-01 09:00")
	fmt.Println(t)
}
