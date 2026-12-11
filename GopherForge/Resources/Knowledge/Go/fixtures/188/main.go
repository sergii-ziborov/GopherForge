// go.semantics.188 — http.DefaultClient has no timeout; a Client.Timeout ends the call and cancels the server's request context.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
)

func main() {
	fmt.Println("DefaultClient.Timeout:", http.DefaultClient.Timeout)

	cancelled := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done() // a handler that never finishes on its own
		cancelled <- r.Context().Err()
	}))
	defer srv.Close()

	client := &http.Client{Timeout: 100 * time.Millisecond}
	_, err := client.Get(srv.URL)
	fmt.Println("client error mentions timeout:", strings.Contains(err.Error(), "Client.Timeout exceeded"))

	select {
	case err := <-cancelled:
		fmt.Println("handler context:", err, "| is Canceled:", errors.Is(err, context.Canceled))
	case <-time.After(5 * time.Second):
		fmt.Println("handler context was never cancelled")
	}
}
