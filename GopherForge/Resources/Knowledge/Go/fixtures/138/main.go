// go.semantics.138 — f.Add seeds must match the fuzz target's parameters; vet's tests check (also run by go test) rejects f.Add(42) for a string target.
// The fuzz target is in main_test.go: the tests check looks only at _test.go files.
package main

import "fmt"

func Reverse(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

func main() {
	fmt.Println(Reverse("gopher"))
}
