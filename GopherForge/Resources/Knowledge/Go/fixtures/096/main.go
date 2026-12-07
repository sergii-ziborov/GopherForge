// go.semantics.096 — Client.Do returns a nil error for a 404: an HTTP error status is still a response.
package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// roundTripFunc is an in-memory transport: nothing touches the network.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func notFound(r *http.Request) (*http.Response, error) {
	return &http.Response{
		Status:     "404 Not Found",
		StatusCode: http.StatusNotFound,
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header:     http.Header{"Content-Type": {"text/plain"}},
		Body:       io.NopCloser(strings.NewReader("no such item")),
		Request:    r,
	}, nil
}

func refused(*http.Request) (*http.Response, error) {
	return nil, errors.New("connection refused (simulated)")
}

func main() {
	req, err := http.NewRequest("GET", "http://example.test/items/7", nil)
	if err != nil {
		panic(err)
	}

	client := &http.Client{Transport: roundTripFunc(notFound)}
	resp, err := client.Do(req)
	fmt.Println("404 reply: err =", err)
	if err == nil {
		defer resp.Body.Close()
		fmt.Println("404 reply: StatusCode =", resp.StatusCode)
	}

	failing := &http.Client{Transport: roundTripFunc(refused)}
	_, err = failing.Do(req)
	fmt.Println("transport failure: err != nil is", err != nil)
}
