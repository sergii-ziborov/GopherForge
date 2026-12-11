// go.semantics.127 — a b.Loop benchmark runs its function once per measurement; a b.N benchmark reruns it, setup included, as N ramps up.
// testing.Benchmark lets an ordinary program run a benchmark function the way go test -bench does.
package main

import (
	"fmt"
	"testing"
)

var sink int

func parse(data []int) int {
	n := 0
	for _, v := range data {
		n += v
	}
	return n
}

func loadFixture(setups *int) []int {
	*setups++ // stands in for slow setup work
	return []int{1, 2, 3}
}

func main() {
	setups := 0
	testing.Benchmark(func(b *testing.B) {
		data := loadFixture(&setups)
		for b.Loop() {
			parse(data)
		}
	})
	fmt.Println("b.Loop: setup ran", setups, "time(s)")

	setups = 0
	testing.Benchmark(func(b *testing.B) {
		data := loadFixture(&setups)
		for range b.N {
			sink = parse(data)
		}
	})
	fmt.Println("b.N: setup ran more than once:", setups > 1)
}
