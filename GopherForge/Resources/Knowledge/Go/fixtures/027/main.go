// go.semantics.027 — map iteration order is unspecified; sort the keys when order matters.
//
// One run cannot show whether the order varies or repeats, so this program
// prints neither order. It checks the guarantee that does hold (each pass visits
// every key exactly once) and then prints the entries in sorted key order.
package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

func main() {
	m := map[string]int{"a": 1, "b": 2, "c": 3}
	for pass := 0; pass < 2; pass++ {
		var seen []string
		for k := range m {
			seen = append(seen, k)
		}
		slices.Sort(seen)
		if !slices.Equal(seen, []string{"a", "b", "c"}) {
			panic("a pass missed or repeated a key")
		}
	}

	var out []string
	for _, k := range slices.Sorted(maps.Keys(m)) {
		out = append(out, fmt.Sprintf("%s=%d", k, m[k]))
	}
	fmt.Println(strings.Join(out, " "))
}
