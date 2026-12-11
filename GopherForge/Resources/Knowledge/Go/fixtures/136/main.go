// go.semantics.136 — t.Fatal (FailNow) must be called from the test goroutine; go vet's testinggoroutine check reports this call.
// In a real project TestFetch lives in a _test.go file; vet checks it the same way here.
package main

import (
	"errors"
	"fmt"
	"testing"
)

func fetch() (string, error) { return "", errors.New("offline") }

func TestFetch(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := fetch(); err != nil {
			t.Fatal(err) // runtime.Goexit ends this goroutine, not the test
		}
	}()
	<-done
}

func main() {
	fmt.Println(fetch())
}
