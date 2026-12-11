// go.semantics.190 — http.MaxBytesReader fails the read once the body exceeds the limit.
package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
)

func handler(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8)
	data, err := io.ReadAll(r.Body)
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		return
	}
	fmt.Fprintf(w, "got %q", data)
}

func main() {
	for _, body := range []string{"tiny", "far too large"} {
		rec := httptest.NewRecorder()
		handler(rec, httptest.NewRequest("POST", "/upload", strings.NewReader(body)))
		fmt.Println(rec.Code, strings.TrimSpace(rec.Body.String()))
	}
}
