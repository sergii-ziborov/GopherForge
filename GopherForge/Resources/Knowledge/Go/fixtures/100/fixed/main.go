// Contrast for go.semantics.100: check err first; close the body only after a
// successful Do, when resp and resp.Body are guaranteed non-nil.
package main

import (
	"errors"
	"fmt"
	"net/http"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fetch(client *http.Client, req *http.Request) error {
	resp, err := client.Do(req)
	if err != nil {
		fmt.Println("resp == nil:", resp == nil)
		return err
	}
	defer resp.Body.Close()
	return nil
}

func main() {
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused (simulated)")
	})}
	req, err := http.NewRequest("GET", "http://example.test/items/7", nil)
	if err != nil {
		panic(err)
	}
	fmt.Println(fetch(client, req))
}
