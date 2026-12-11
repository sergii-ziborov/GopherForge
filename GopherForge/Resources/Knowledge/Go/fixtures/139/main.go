// go.semantics.139 — go test runs a subset of go vet before any test, printf included: %d with a string argument fails the build.
// In a real project TestName lives in name_test.go; vet checks it the same way here.
package main

import (
	"fmt"
	"testing"
)

func Name(n int) string {
	if n == 7 {
		return "seven"
	}
	return "?"
}

func TestName(t *testing.T) {
	got := Name(7)
	if got != "seven" {
		t.Errorf("Name(7) = %d", got)
	}
}

func main() {
	fmt.Println(Name(7))
}
