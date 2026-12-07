// go.semantics.100 — when Client.Do fails, resp is nil: deferring resp.Body.Close() before the err check panics.
package main

import (
	"errors"
	"fmt"
	"net/http"
)

// roundTripFunc is an in-memory transport: nothing touches the network.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fetch(client *http.Client, req *http.Request) error {
	resp, err := client.Do(req)
	fmt.Println("err != nil:", err != nil, "resp == nil:", resp == nil)
	defer resp.Body.Close() // evaluates resp.Body now: resp is nil
	if err != nil {
		return err
	}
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
