// Contrast for go.semantics.098: time.Now carries a monotonic clock reading
// and Round(0) strips it. Same instant and location, yet == reports false.
package main

import (
	"fmt"
	"time"
)

func main() {
	now := time.Now()
	wall := now.Round(0)
	fmt.Println(now == wall, now.Equal(wall))
}
